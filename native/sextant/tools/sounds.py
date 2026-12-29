import ctypes as C, json, sys, numpy as np, time, wave, os
A=C.CDLL(sys.argv[1]); A.move_plugin_init_v2.restype=C.c_void_p
class Api(C.Structure): _fields_=[('v',C.c_uint32),('create',C.CFUNCTYPE(C.c_void_p,C.c_char_p,C.c_char_p)),('destroy',C.CFUNCTYPE(None,C.c_void_p)),('midi',C.CFUNCTYPE(None,C.c_void_p,C.c_char_p,C.c_int,C.c_int)),('set',C.CFUNCTYPE(None,C.c_void_p,C.c_char_p,C.c_char_p)),('get',C.CFUNCTYPE(C.c_int,C.c_void_p,C.c_char_p,C.c_char_p,C.c_int)),('err',C.c_void_p),('render',C.CFUNCTYPE(None,C.c_void_p,C.c_void_p,C.c_int))]
api=C.cast(A.move_plugin_init_v2(None),C.POINTER(Api)).contents
def new(d='/nowhere'): return api.create(d.encode(),None)
def get(i,k):
    b=C.create_string_buffer(65536); n=api.get(i,k.encode(),b,65536); return b.value.decode() if n>=0 else None
def put(i,k,v): api.set(i,k.encode(),str(v).encode())
def ren(i,sec):
    n=int(sec*44100/128); o=np.zeros((n*128,2),np.int16)
    for k in range(n): api.render(i,o[k*128:].ctypes.data,128)
    return o.astype(float)/32768
def note(i,n,v=100): api.midi(i,bytes([0x90,n,v]),3,0)
if __name__=='__main__':
    i=new(); print('params',len(json.loads(get(i,'chain_params')))); json.loads(get(i,'ui_hierarchy'))
    out=sys.argv[2]; os.makedirs(out,exist_ok=True)
    for b,bn in enumerate(r['label'] for r in json.loads(get(i,'bank_list'))):
        put(i,'bank_select',b)
        for p,pn in enumerate(json.loads(get(i,'preset_names'))):
            i2=new(); put(i2,'bank_select',b); put(i2,'preset',p); notes=[36] if bn=='Bass' else [72] if bn=='Leads' else [48,55,60,64]
            for n in notes: note(i2,n)
            x=ren(i2,2.5)
            for n in notes: note(i2,n,0)
            t=time.time(); y=ren(i2,2.5); cpu=(time.time()-t)/2.5*100
            z=np.concatenate([x,y]); m=x.mean(1); S=np.abs(np.fft.rfft(m[:88200]*np.hanning(88200)))**2; f=np.fft.rfftfreq(88200,1/44100)
            cen=(S*f).sum()/S.sum(); soft=new(); put(soft,'bank_select',b); put(soft,'preset',p)
            for n in notes: note(soft,n,40)
            q=ren(soft,1); db=lambda a:20*np.log10(np.sqrt((a**2).mean())+1e-9)
            c=np.corrcoef(x[:,0],x[:,1])[0,1]
            print(f"{bn:8}{pn:18} peak {np.abs(z).max():.2f} rms {db(x):6.1f}  0.1s {db(x[2205:8820]):6.1f} 2.4s {db(x[-8820:]):6.1f} end {db(y[-4410:]):6.1f} soft {db(q)-db(x[:44100]):5.1f} centroid {cen:6.0f} LR {c:.2f}")
            w=wave.open(f"{out}/{bn}-{pn}.wav".replace(' ','_'),'wb'); w.setnchannels(2); w.setsampwidth(2); w.setframerate(44100); w.writeframes((z*32767).astype(np.int16).tobytes()); w.close()
            api.destroy(i2); api.destroy(soft)
    s=get(i,'state'); put(i,'op3_level',41); put(i,'filter_type','LP 24 dB'); put(i,'cutoff',33.5); put(i,'delay_time','1/16'); s=get(i,'state'); j=new(); put(j,'state',s); print('state round trip', get(j,'state')==s, len(s), get(j,'delay_time'), get(j,'filter_type'))
