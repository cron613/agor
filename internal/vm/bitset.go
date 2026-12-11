package vm
import ("fmt";"math/bits";"sync")
type Bitset struct {mu sync.Mutex; n int64; words []uint64}
func NewBitset(n int64)(*Bitset,error){if n<0||n>1<<26{return nil,fmt.Errorf("bitset size must be 0..67108864")};return &Bitset{n:n,words:make([]uint64,(n+63)/64)},nil}
func (b *Bitset) Len()int64{return b.n}
func (b *Bitset) attr(name string)(any,error){
 if name=="intersection"||name=="union"||name=="xor"||name=="difference"||name=="invert" {return &Builtin{Name:name,Fn:func(a []any)(any,error){return b.combine(name,a)}},nil}
 switch name {case "set","clear","toggle","test","count","reset":default:return nil,fmt.Errorf("unknown bitset method %s",name)}
 return &Builtin{Name:name,Fn:func(a []any)(any,error){
 b.mu.Lock();defer b.mu.Unlock()
 if name=="count"||name=="reset"{if len(a)!=0{return nil,fmt.Errorf("%s requires no arguments",name)};if name=="reset"{for i:=range b.words{b.words[i]=0};return nil,nil};var n int64;for _,w:=range b.words{n+=int64(bits.OnesCount64(w))};return n,nil}
 if len(a)!=1{return nil,fmt.Errorf("%s requires one index",name)};i,ok:=a[0].(int64);if !ok||i<0||i>=b.n{return nil,fmt.Errorf("bitset index out of range")};w:=&b.words[i/64];m:=uint64(1)<<uint(i%64)
 switch name{case "set":*w|=m;case "clear":*w &^=m;case "toggle":*w^=m;case "test":return *w&m!=0,nil};return nil,nil
 }},nil
}

func (b *Bitset) snapshot()[]uint64{b.mu.Lock();defer b.mu.Unlock();return append([]uint64(nil),b.words...)}
func (b *Bitset) combine(name string,args []any)(any,error){
 var other *Bitset
 if name=="invert"{if len(args)!=0{return nil,fmt.Errorf("invert requires no arguments")}}else{if len(args)!=1{return nil,fmt.Errorf("%s requires one bitset",name)};var ok bool;other,ok=args[0].(*Bitset);if !ok||other.n!=b.n{return nil,fmt.Errorf("bitsets must have equal sizes")}}
 a:=b.snapshot()
 if name=="invert"{for i:=range a{a[i]=^a[i]}}else{c:=a;if other!=b{c=other.snapshot()};for i:=range a{switch name{case "intersection":a[i]&=c[i];case "union":a[i]|=c[i];case "xor":a[i]^=c[i];case "difference":a[i] &^=c[i]}}}
 if rem:=b.n%64;rem!=0{a[len(a)-1]&=(uint64(1)<<uint(rem))-1}
 return &Bitset{n:b.n,words:a},nil
}
