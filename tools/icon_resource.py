#!/usr/bin/env python3
"""Generate a Windows AMD64 COFF resource object from assets/icon.ico.
Requires Python 3 only. The generated object is committed, so Go builds need no resource compiler.
"""
from pathlib import Path
import struct

ROOT = Path(__file__).resolve().parents[1]

def pack(fmt, *args):
    return struct.pack('<' + fmt, *args)

def build(ico):
    reserved, kind, count = struct.unpack_from('<HHH', ico)
    if reserved or kind != 1 or not count:
        raise ValueError('Not a valid ICO')
    images, group = [], bytearray(pack('HHH', 0, 1, count))
    for i in range(count):
        w,h,colors,r,planes,bits,size,offset = struct.unpack_from('<BBBBHHII',ico,6+16*i)
        images.append(ico[offset:offset+size])
        group.extend(pack('BBBBHHIH',w,h,colors,r,planes,bits,size,i+1))
    # PE resource tree: type -> ID -> language -> data entry.
    data = bytearray()
    relocs = []
    def reserve(n):
        pos=len(data); data.extend(bytes(n)); return pos
    def write(pos, blob): data[pos:pos+len(blob)]=blob
    def directory(entries):
        pos=reserve(16+8*len(entries));write(pos,pack('IIHHHH',0,0,0,0,0,len(entries)));return pos
    root=directory([3,14])
    leaves=[]
    for j,(typ,items) in enumerate([(3,list(enumerate(images,1))),(14,[(1,bytes(group))])]):
        sub=directory(items);write(root+16+j*8,pack('II',typ,0x80000000|sub))
        for k,(ident,blob) in enumerate(items):
            lang=directory([1033]);write(sub+16+k*8,pack('II',ident,0x80000000|lang))
            entry=reserve(16);write(lang+16,pack('II',1033,entry));leaves.append((entry,blob))
    for entry,blob in leaves:
        reserve((-len(data))%4);offset=len(data);data.extend(blob)
        write(entry,pack('IIII',offset,len(blob),0,0));relocs.append(pack('IIH',entry,0,3))
    reserve((-len(data))%4)
    raw=60; rel=raw+len(data); sym=rel+10*len(relocs)
    # Single .rsrc section, one section symbol, AMD64 ADDR32NB relocations.
    header=pack('HHIIIHH',0x8664,1,0,sym,1,0,0)
    section=pack('8sIIIIIIHHI',b'.rsrc',0,0,len(data),raw,rel,0,len(relocs),0,0x40300040)
    symbol=pack('8sIhHBB',b'.rsrc',0,1,0,3,0)
    return header+section+data+b''.join(relocs)+symbol+pack('I',4)

if __name__ == '__main__':
    (ROOT/'resource_windows_amd64.syso').write_bytes(build((ROOT/'assets/icon.ico').read_bytes()))
