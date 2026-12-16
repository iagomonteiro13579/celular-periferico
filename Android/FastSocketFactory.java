package br.local.remoteteclado;

import java.io.IOException;
import java.net.InetAddress;
import java.net.Socket;
import javax.net.SocketFactory;

// Configure the TCP transport underneath OkHttp's pinned TLS connection.
public final class FastSocketFactory extends SocketFactory {
    private final SocketFactory base=SocketFactory.getDefault();
    private Socket tune(Socket s) throws IOException {
        try {
            s.setTcpNoDelay(true);
            return s;
        } catch(IOException e) {
            s.close();
            throw e;
        }
    }
    @Override public Socket createSocket() throws IOException {return tune(base.createSocket());}
    @Override public Socket createSocket(String h,int p) throws IOException {return tune(base.createSocket(h,p));}
    @Override public Socket createSocket(InetAddress h,int p) throws IOException {return tune(base.createSocket(h,p));}
    @Override public Socket createSocket(String h,int p,InetAddress l,int q) throws IOException {return tune(base.createSocket(h,p,l,q));}
    @Override public Socket createSocket(InetAddress h,int p,InetAddress l,int q) throws IOException {return tune(base.createSocket(h,p,l,q));}
}
