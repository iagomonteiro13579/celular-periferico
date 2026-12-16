package br.local.remoteteclado;

import android.app.Activity;
import android.os.Bundle;
import android.content.Intent;
import android.hardware.Camera;
import android.view.*;
import android.widget.*;
import com.google.zxing.*;
import com.google.zxing.common.HybridBinarizer;
import com.google.zxing.qrcode.QRCodeReader;
import java.util.concurrent.*;
import java.util.concurrent.atomic.AtomicBoolean;

@SuppressWarnings("deprecation")
public final class Scan extends Activity implements SurfaceHolder.Callback {
    private Camera cam;
    private SurfaceView preview;
    private final ExecutorService worker=Executors.newSingleThreadExecutor();
    private final AtomicBoolean decoding=new AtomicBoolean();
    private boolean done;
    @Override public void onCreate(Bundle b){
        super.onCreate(b);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
        LinearLayout root=new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        TextView tip=new TextView(this);
        tip.setText("No PC, clique em Parear APK.\nEnquadre o QR inteiro na câmera.");
        tip.setGravity(Gravity.CENTER); tip.setTextSize(18);tip.setPadding(20,48,20,30);
        root.addView(tip);
        preview=new SurfaceView(this);
        preview.getHolder().addCallback(this);
        root.addView(preview,new LinearLayout.LayoutParams(-1,0,1));
        Button cancel=new Button(this);cancel.setText("Voltar");cancel.setOnClickListener(v->finish());root.addView(cancel);
        setContentView(root);
    }
    @Override public void surfaceCreated(SurfaceHolder h){open(h);}
    @Override public void surfaceChanged(SurfaceHolder h,int f,int w,int height){}
    @Override public void surfaceDestroyed(SurfaceHolder h){release();}
    @Override public void onResume(){super.onResume();if(preview.getHolder().getSurface().isValid())open(preview.getHolder());}
    private void open(SurfaceHolder h){
        if(cam!=null||done)return;
        try{
            cam=Camera.open();
            Camera.Parameters params=cam.getParameters();
            Camera.Size chosen=params.getPreviewSize();
            for(Camera.Size s:params.getSupportedPreviewSizes())if(Math.abs(s.width-1280)<Math.abs(chosen.width-1280))chosen=s;
            params.setPreviewSize(chosen.width,chosen.height);
            if(params.getSupportedFocusModes().contains("continuous-picture"))params.setFocusMode("continuous-picture");
            cam.setParameters(params);cam.setDisplayOrientation(90);cam.setPreviewDisplay(h);
            int width=chosen.width,height=chosen.height;
            cam.setPreviewCallback((frame,c)->{
                if(done||frame==null||!decoding.compareAndSet(false,true))return;
                worker.execute(()->{
                    try{
                        LuminanceSource src=new PlanarYUVLuminanceSource(frame,width,height,0,0,width,height,false);
                        String raw=new QRCodeReader().decode(new BinaryBitmap(new HybridBinarizer(src))).getText();
                        if(Main.validQR(raw))runOnUiThread(()->{
                            if(done||isFinishing())return;
                            done=true;
                            setResult(RESULT_OK,new Intent().putExtra("qr",raw));finish();
                        });
                    }catch(Exception ignored){}finally{decoding.set(false);}
                });
            });
            cam.startPreview();
        }catch(Exception e){
            Toast.makeText(this,"Não foi possível abrir a câmera.",Toast.LENGTH_LONG).show();finish();
        }
    }
    private void release(){
        if(cam!=null){cam.setPreviewCallback(null);cam.stopPreview();cam.release();cam=null;}
    }
    @Override public void onPause(){release();super.onPause();}
    @Override public void onDestroy(){worker.shutdownNow();super.onDestroy();}
}
