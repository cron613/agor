package vm
import("fmt";"sync")
type Buffer struct{mu sync.Mutex;data []byte}
func makeBuffer(a []any)(any,error){if len(a)!=1{return nil,fmt.Errorf("buffer expects size")};n,ok:=a[0].(int64);if !ok||n<0||n>1<<24{return nil,fmt.Errorf("invalid buffer size")};return &Buffer{data:make([]byte,int(n))},nil}
func(b *Buffer)Len()int{return len(b.data)}
func packedIndex(v any,n int)(int,error){i,ok:=v.(int64);if !ok{return 0,fmt.Errorf("integer index required")};if i<0{i+=int64(n)};if i<0||i>=int64(n){return 0,fmt.Errorf("index out of range")};return int(i),nil}
func(b *Buffer)get(v any)(any,error){i,e:=packedIndex(v,b.Len());if e!=nil{return nil,e};b.mu.Lock();defer b.mu.Unlock();return int64(b.data[i]),nil}
func(b *Buffer)set(v,x any)error{i,e:=packedIndex(v,b.Len());if e!=nil{return e};n,ok:=x.(int64);if !ok||n<0||n>255{return fmt.Errorf("byte must be in 0..255")};b.mu.Lock();defer b.mu.Unlock();b.data[i]=byte(n);return nil}
type Tensor struct{mu sync.Mutex;shape []int;kind string;i32 []int32;i64 []int64}
func makeTensor(a []any)(any,error){
 if len(a)!=2{return nil,fmt.Errorf("tensor expects shape and type")}
 l,ok:=a[0].(*List);k,ok2:=a[1].(string);if !ok||!ok2||(k!="i32"&&k!="i64"){return nil,fmt.Errorf("tensor supports i32 and i64")}
 dims:=l.Snapshot();if len(dims)<1||len(dims)>16{return nil,fmt.Errorf("invalid tensor rank")}
 t:=&Tensor{kind:k};n:=1
 for _,v:=range dims{d,ok:=v.(int64);if !ok||d<1||d>int64((1<<20)/n){return nil,fmt.Errorf("invalid tensor size")};n*=int(d);t.shape=append(t.shape,int(d))}
 if k=="i32"{t.i32=make([]int32,n)}else{t.i64=make([]int64,n)};return t,nil
}
func(t *Tensor)Len()int{if t.kind=="i32"{return len(t.i32)};return len(t.i64)}
func(t *Tensor)offset(v any)(int,error){l,ok:=v.(*List);if !ok{return 0,fmt.Errorf("tensor index must be list")};a:=l.Snapshot();if len(a)!=len(t.shape){return 0,fmt.Errorf("tensor rank mismatch")};n:=0;for j,x:=range a{i,e:=packedIndex(x,t.shape[j]);if e!=nil{return 0,e};n=n*t.shape[j]+i};return n,nil}
func(t *Tensor)get(v any)(any,error){i,e:=t.offset(v);if e!=nil{return nil,e};t.mu.Lock();defer t.mu.Unlock();if t.kind=="i32"{return int64(t.i32[i]),nil};return t.i64[i],nil}
func(t *Tensor)set(v,x any)error{i,e:=t.offset(v);if e!=nil{return e};n,ok:=x.(int64);if !ok{return fmt.Errorf("integer required")};t.mu.Lock();defer t.mu.Unlock();if t.kind=="i32"{if n< -2147483648||n>2147483647{return fmt.Errorf("i32 overflow")};t.i32[i]=int32(n)}else{t.i64[i]=n};return nil}
func(t *Tensor)attr(name string)(any,error){switch name{case "get","set","shape":default:return nil,fmt.Errorf("unknown tensor method")};return &Builtin{Name:name,Fn:func(a []any)(any,error){switch name{case "get":if len(a)==1{return t.get(a[0])};case "set":if len(a)==2{return nil,t.set(a[0],a[1])};case "shape":if len(a)==0{l:=&List{};for _,d:=range t.shape{l.Items=append(l.Items,int64(d))};return l,nil}};return nil,fmt.Errorf("wrong tensor method arity")}},nil}
