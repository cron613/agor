package vm
import ("fmt";"math/bits";"sync")
type Bitset struct {mu sync.Mutex; n int64; words []uint64}
func NewBitset(n int64)(*Bitset,error){if n<0||n>1<<26{return nil,fmt.Errorf("bitset size must be 0..67108864")};return &Bitset{n:n,words:make([]uint64,(n+63)/64)},nil}
func (b *Bitset) Len()int64{return b.n}
func (b *Bitset) attr(name string)(any,error){
 switch name {case "set","clear","toggle","test","count","reset":default:return nil,fmt.Errorf("unknown bitset method %s",name)}
 return &Builtin{Name:name,Fn:func(a []any)(any,error){
 b.mu.Lock();defer b.mu.Unlock()
 if name=="count"||name=="reset"{if len(a)!=0{return nil,fmt.Errorf("%s requires no arguments",name)};if name=="reset"{for i:=range b.words{b.words[i]=0};return nil,nil};var n int64;for _,w:=range b.words{n+=int64(bits.OnesCount64(w))};return n,nil}
 if len(a)!=1{return nil,fmt.Errorf("%s requires one index",name)};i,ok:=a[0].(int64);if !ok||i<0||i>=b.n{return nil,fmt.Errorf("bitset index out of range")};w:=&b.words[i/64];m:=uint64(1)<<uint(i%64)
 switch name{case "set":*w|=m;case "clear":*w &^=m;case "toggle":*w^=m;case "test":return *w&m!=0,nil};return nil,nil
 }},nil
}
