package br.local.remoteteclado;

import android.Manifest;
import android.annotation.SuppressLint;
import android.app.Activity;
import android.content.*;
import android.content.pm.PackageManager;
import android.net.wifi.WifiManager;
import android.os.*;
import android.view.*;
import android.webkit.*;
import android.widget.Toast;
import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.cert.*;
import java.util.concurrent.TimeUnit;
import javax.net.ssl.*;
import okhttp3.*;
import org.json.JSONObject;

public final class Main extends Activity {
    private static final String ORIGIN="https://remote.invalid/";
    private SharedPreferences prefs;
    private WebView view;
    private volatile String host="",pin="",token="";
    private volatile boolean visible,connected;
    private volatile int discovery;
    private volatile WebSocket socket;
    private OkHttpClient client;
    private String clientPin="";
    private volatile int current=-1;
    private WifiManager.WifiLock wifi;

    // Only the foreground, authenticated controller requests low latency.
    private void setConnected(boolean active){
        connected=active && visible;
        if(Build.VERSION.SDK_INT<29)return;
        try{
            if(connected && wifi==null){
                WifiManager wm=getApplicationContext().getSystemService(WifiManager.class);
                if(wm==null)return;
                wifi=wm.createWifiLock(WifiManager.WIFI_MODE_FULL_LOW_LATENCY,"Remote:input");
                wifi.setReferenceCounted(false);
            }
            if(wifi!=null){
                if(connected && !wifi.isHeld())wifi.acquire();
                else if(!connected && wifi.isHeld())wifi.release();
            }
        }catch(RuntimeException ignored){} // Optional on devices with restricted Wi-Fi APIs.
    }

    static boolean privateIP(String address){
        if(address==null||!address.matches("[0-9]{1,3}(\\.[0-9]{1,3}){3}"))return false;
        for(String octet:address.split("\\."))if(Integer.parseInt(octet)>255 || octet.length()>1 && octet.startsWith("0"))return false;
        int second=Integer.parseInt(address.split("\\.")[1]);
        return address.startsWith("10.") || address.startsWith("192.168.") || (address.startsWith("172.")&&second>=16&&second<=31);
    }
    static boolean validQR(String raw){
        if(raw==null)return false;
        String[] a=raw.split("\\|",-1);
        return a.length==4 && a[0].equals("rtm2") && a[1].endsWith(":47831") &&
            privateIP(a[1].substring(0,a[1].length()-6)) && a[2].matches("[0-9a-f]{64}") && a[3].matches("[A-Za-z0-9_-]{32}");
    }
    @Override @SuppressLint({"SetJavaScriptEnabled","AddJavascriptInterface"})
    public void onCreate(Bundle b){
        super.onCreate(b);
        prefs=getSharedPreferences("remote",MODE_PRIVATE);
        host=prefs.getString("host","");pin=prefs.getString("pin","");
        view=new WebView(this);
        view.setBackgroundColor(0xff101313);
        view.setOnApplyWindowInsetsListener((v,insets)->{
            v.setPadding(insets.getSystemWindowInsetLeft(),insets.getSystemWindowInsetTop(),
                         insets.getSystemWindowInsetRight(),insets.getSystemWindowInsetBottom());
            return insets.consumeSystemWindowInsets();
        });
        WebSettings s=view.getSettings();
        s.setJavaScriptEnabled(true);s.setDomStorageEnabled(true);
        s.setAllowContentAccess(false);s.setAllowFileAccess(false);
        s.setMixedContentMode(WebSettings.MIXED_CONTENT_NEVER_ALLOW);
        s.setSupportZoom(false);s.setBuiltInZoomControls(false);
        view.setWebViewClient(new WebViewClient(){
            @Override public boolean shouldOverrideUrlLoading(WebView v,WebResourceRequest req){return true;}
            @Override public WebResourceResponse shouldInterceptRequest(WebView v,WebResourceRequest request){
                String url=request.getUrl().toString();
                for(String file:new String[]{"phone.html","phone.js","style.css"}){
                    if(url.equals(ORIGIN+file)){
                        String mime=file.endsWith(".js")?"application/javascript":file.endsWith(".css")?"text/css":"text/html";
                        try{return new WebResourceResponse(mime,"UTF-8",getAssets().open(file));}catch(IOException ignored){}
                    }
                }
                return new WebResourceResponse("text/plain","UTF-8",new ByteArrayInputStream(new byte[0]));
            }
        });
        view.addJavascriptInterface(new Bridge(),"RemoteNative");
        setContentView(view);view.loadUrl(ORIGIN+"phone.html");
    }
    @Override public void onResume(){
        super.onResume();visible=true;view.onResume();listen();
        view.evaluateJavascript("window.remoteResume?.()",null);
    }
    @Override public void onPause(){
        visible=false;discovery++;setConnected(false);
        if(socket!=null){socket.close(1000,"pause");socket=null;}
        view.evaluateJavascript("window.remotePause?.()",null);view.onPause();super.onPause();
    }
    @Override public void onDestroy(){
        view.removeJavascriptInterface("RemoteNative");view.destroy();super.onDestroy();
    }
    private void scan(){
        if(checkSelfPermission(Manifest.permission.CAMERA)!=PackageManager.PERMISSION_GRANTED)
            requestPermissions(new String[]{Manifest.permission.CAMERA},10);
        else startActivityForResult(new Intent(this,Scan.class),11);
    }
    @Override public void onRequestPermissionsResult(int id,String[] names,int[] grants){
        super.onRequestPermissionsResult(id,names,grants);
        if(id==10 && grants.length>0 && grants[0]==PackageManager.PERMISSION_GRANTED)scan();
        else Toast.makeText(this,"A câmera só é usada para ler o QR do PC.",Toast.LENGTH_LONG).show();
    }
    @Override protected void onActivityResult(int id,int result,Intent data){
        super.onActivityResult(id,result,data);
        if(id!=11||result!=RESULT_OK||data==null)return;
        String raw=data.getStringExtra("qr");
        if(!validQR(raw))return;
        String[] a=raw.split("\\|");
        host=a[1].split(":")[0];pin=a[2];token=a[3];
        view.loadUrl(ORIGIN+"phone.html");
    }
    private void listen(){
        int generation=++discovery;
        if(pin.length()!=64 || !visible)return;
        final String expected="RTM2:"+pin.substring(0,24);
        new Thread(()->{
            try(DatagramSocket ds=new DatagramSocket(null)){
                ds.setReuseAddress(true);ds.bind(new InetSocketAddress(47832));ds.setSoTimeout(1000);
                while(visible && discovery==generation){
                    DatagramPacket msg=new DatagramPacket(new byte[100],100);
                    try{ds.receive(msg);}catch(SocketTimeoutException e){continue;}
                    String ip=msg.getAddress().getHostAddress();
                    if(connected||ip.equals(host)||!privateIP(ip)||!expected.equals(new String(msg.getData(),0,msg.getLength(),StandardCharsets.US_ASCII)))continue;
                    runOnUiThread(()->{
                        if(!connected && discovery==generation && visible){
                            host=ip;view.evaluateJavascript("window.remoteRetry?.()",null);
                        }
                    });
                }
            }catch(IOException ignored){} // Last known IP and manual address remain available.
        },"Remote-LAN").start();
    }
    private static String hex(byte[] bytes){
        StringBuilder out=new StringBuilder();
        for(byte b:bytes)out.append(Integer.toHexString((b&255)+256).substring(1));
        return out.toString();
    }
    private OkHttpClient transport(final String expected) throws Exception{
        if(client!=null && clientPin.equals(expected))return client;
        X509TrustManager trust=new X509TrustManager(){
            public X509Certificate[] getAcceptedIssuers(){return new X509Certificate[0];}
            public void checkClientTrusted(X509Certificate[] c,String a)throws CertificateException{throw new CertificateException();}
            public void checkServerTrusted(X509Certificate[] chain,String auth)throws CertificateException{
                if(chain==null||chain.length!=1)throw new CertificateException();
                try{
                    chain[0].checkValidity();
                    chain[0].verify(chain[0].getPublicKey());
                    String found=hex(MessageDigest.getInstance("SHA-256").digest(chain[0].getPublicKey().getEncoded()));
                    if(!expected.equals(found))throw new CertificateException("wrong PC");
                }catch(Exception e){throw new CertificateException(e);}
            }
        };
        SSLContext ssl=SSLContext.getInstance("TLS");ssl.init(null,new TrustManager[]{trust},null);
        client=new OkHttpClient.Builder().proxy(Proxy.NO_PROXY).socketFactory(new FastSocketFactory()).sslSocketFactory(ssl.getSocketFactory(),trust)
          .followRedirects(false).followSslRedirects(false).connectTimeout(3,TimeUnit.SECONDS)
          .readTimeout(10,TimeUnit.SECONDS).build();
        clientPin=expected;return client;
    }
    private void emit(int id,String kind,String data,int code){
        if(id!=current||!visible||isDestroyed())return;
        view.evaluateJavascript("window.remoteEvent?.("+id+",'"+kind+"',"+JSONObject.quote(data)+","+code+")",null);
    }
    private void open(int id){
        if(socket!=null)socket.cancel();
        socket=null;current=id;setConnected(false);
        final String ip=host,peerPin=pin;
        if(!visible || !privateIP(ip)||peerPin.length()!=64){emit(id,"close","",1006);return;}
        try{
            String addr=ip+":47831";
            Request request=new Request.Builder().url("wss://"+addr+"/socket").header("Origin","https://"+addr).build();
            socket=transport(peerPin).newWebSocket(request,new WebSocketListener(){
                @Override public void onOpen(WebSocket w,Response r){runOnUiThread(()->emit(id,"open","",0));}
                @Override public void onMessage(WebSocket w,String msg){
                    if(msg.length()>512){w.cancel();return;}
                    runOnUiThread(()->{
                        if(current!=id||w!=socket)return;
                        if("ok".equals(msg)||"busy".equals(msg)){
                            setConnected("ok".equals(msg));token="";host=ip;
                            prefs.edit().putString("pin",peerPin).putString("host",ip).apply();
                        }
                        emit(id,"message",msg,0);
                    });
                }
                @Override public void onClosing(WebSocket w,int code,String msg){w.close(1000,null);}
                @Override public void onClosed(WebSocket w,int code,String msg){end(w,code);}
                @Override public void onFailure(WebSocket w,Throwable e,Response r){end(w,1006);}
                private void end(WebSocket w,int code){
                    runOnUiThread(()->{if(w==socket && current==id){socket=null;setConnected(false);emit(id,"close","",code);}});
                }
            });
        }catch(Exception e){emit(id,"close","",1006);}
    }
    final class Bridge {
        @JavascriptInterface public String initial(){return token;}
        @JavascriptInterface public String address(){return host;}
        @JavascriptInterface public void scanQR(){runOnUiThread(Main.this::scan);}
        @JavascriptInterface public void changeAddress(String ip){
            if(privateIP(ip))runOnUiThread(()->{host=ip;view.evaluateJavascript("window.remoteRetry?.()",null);});
        }
        @JavascriptInterface public void start(int id){runOnUiThread(()->open(id));}
        @JavascriptInterface public void write(int id,String data){
            // OkHttp enqueues sends asynchronously. Don't queue movement on the UI thread.
            WebSocket target=socket;
            if(data==null || data.length()>4096 || target==null || !visible || id!=current || target!=socket)return;
            if(target.queueSize()>8192 || !target.send(data))target.cancel();
        }
        @JavascriptInterface public void close(int id){
            runOnUiThread(()->{
                if(id==current && socket!=null){socket.cancel();socket=null;setConnected(false);}
            });
        }
    }
}
