import struct,sys
def parse(path):
    d=open(path,'rb').read()
    (mach,nsec,ts,symptr,nsym,opt,chars)=struct.unpack('<HHIIIHH',d[:20])
    sh=d[20:60]
    name,vs,va,rawsz,rawptr,relptr,lnptr,nrel,nln,sch=struct.unpack('<8sIIIIIIHHI',sh)
    raw=d[rawptr:rawptr+rawsz]
    res=[]
    def rd(off,path):
        _,_,_,_,nn,ni=struct.unpack('<IIHHHH',raw[off:off+16])
        for i in range(nn+ni):
            nid,o=struct.unpack('<II',raw[off+16+8*i:off+24+8*i])
            key=(nid&0x7fffffff) if not nid&0x80000000 else ('name',nid&0x7fffffff)
            if o&0x80000000: rd(o&0x7fffffff,path+[key])
            else:
                dofs,sz,cp,_=struct.unpack('<IIII',raw[o:o+16])
                res.append((path+[key],raw[dofs:dofs+sz]))
    rd(0,[])
    return res
if __name__=='__main__':
    for p,b in parse(sys.argv[1]): print(p,len(b),b[:20])
