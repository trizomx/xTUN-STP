import sys
import asyncio as a, os, uuid, base64, json, secrets, tempfile, subprocess, contextlib, pathlib
from cryptography.hazmat.primitives.asymmetric.x25519 import X25519PrivateKey
os.chdir(pathlib.Path(__file__).parent)
v4='127.0.0.1'
sni='relay.test'
uid=str(uuid.uuid4())
short=secrets.token_hex(6)
key=X25519PrivateKey.generate()
def enc(b): return base64.urlsafe_b64encode(b).decode().rstrip('=')
def stream(server=False):
    r=dict(target='127.0.0.1:19143',serverNames=[sni],privateKey=enc(key.private_bytes_raw()),shortIds=[short]) if server else dict(serverName=sni,fingerprint='firefox',publicKey=enc(key.public_key().public_bytes_raw()),shortId=short)
    return dict(network='xhttp',security='reality',realitySettings=r,xhttpSettings=dict(path='/download',mode='auto'))
counts={v4:[0,0]}
async def relay(ip,r,w):
    rr,ww=await a.open_connection(v4,19101)
    async def pump(src,dest,i):
        try:
            while data:=await src.read(65536):
                counts[ip][i]+=len(data)
                dest.write(data)
                await dest.drain()
        except OSError: pass
        finally: dest.close()
    await a.gather(pump(r,ww,0),pump(rr,w,1))
async def run():
  with tempfile.TemporaryDirectory() as tmp, contextlib.ExitStack() as stack:
    cert=tmp+'/cert.pem'
    subprocess.run(['openssl','req','-x509','-newkey','ec','-pkeyopt','ec_paramgen_curve:P-256','-nodes','-subj','/CN='+sni,'-addext','subjectAltName=DNS:relay.test','-out',cert,'-keyout',cert],check=True,stderr=subprocess.DEVNULL)
    def launch(args):
        p=subprocess.Popen(args,stdout=log,stderr=log)
        stack.callback(p.wait)
        stack.callback(p.terminate)
        return p
    log=stack.enter_context(open(tmp+'/xray.log','w'))
    target=launch(['openssl','s_server','-accept','127.0.0.1:19143','-cert',cert,'-alpn','h2,http/1.1','-www','-quiet'])
    def xray(name,ib,ob):
        path=tmp+'/'+name+'.json'
        pathlib.Path(path).write_text(json.dumps(dict(log=dict(loglevel='info'),inbounds=[ib],outbounds=[ob])))
        return launch([os.environ.get('XRAY','xray'),'run','-c',path])
    backend=xray('server',dict(listen=v4,port=19101,protocol='vless',settings=dict(clients=[dict(id=uid)],decryption='none'),streamSettings=stream(True)),dict(protocol='freedom'))
    relay_server=await a.start_server(lambda r,w:relay(v4,r,w),v4,50001)
    stack.callback(relay_server.close)
    client=xray('client',dict(listen=v4,port=19110,protocol='dokodemo-door',settings=dict(address=v4,port=19105,network='tcp')),dict(protocol='vless',settings=dict(vnext=[dict(address=v4,port=50001,users=[dict(id=uid,encryption='none')])]),streamSettings=stream()))
    await a.sleep(.5)
    if not all(p.poll() is None for p in [backend,target,client]):
        raise RuntimeError('startup failed')

    for case in sys.argv[2:]:
        before=counts[v4][0]
        proc=await a.create_subprocess_exec(sys.argv[1],*case.split(),env=dict(os.environ,LAB_UPLINK='xhttp'))
        try:
            rc=await a.wait_for(proc.wait(),timeout=25+int(os.getenv("LAB_SECONDS","6")))
        finally:
            if proc.returncode is None:
                proc.kill()
                await proc.wait()
        up=counts[v4][0]-before
        print(case, 'XHTTP uplink bytes', up, file=sys.stderr,flush=True)
        if rc or up<=1000:
            raise RuntimeError('XHTTP transfer failed')
a.run(run())
