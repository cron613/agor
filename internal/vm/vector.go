package vm
import ("fmt";"sync";"math";"agor/internal/bytecode")
type Vector struct {mu sync.Mutex; kind string; ints []int64; floats []float64}
func (v *Vector) size() int {if v.kind=="vector[int]" {return len(v.ints)};return len(v.floats)}
func (v *Vector) Len() int {v.mu.Lock();defer v.mu.Unlock();return v.size()}
func (v *Vector) at(i int) any {if v.kind=="vector[int]" {return v.ints[i]};return v.floats[i]}
func (v *Vector) Snapshot() []any {v.mu.Lock();defer v.mu.Unlock();a:=make([]any,v.size());for i:=range a {a[i]=v.at(i)};return a}
func (v *Vector) push(x any) error {v.mu.Lock();defer v.mu.Unlock();if v.kind=="vector[int]" {n,ok:=x.(int64);if !ok{return fmt.Errorf("vector requires int")};v.ints=append(v.ints,n)}else{n,ok:=x.(float64);if !ok{return fmt.Errorf("vector requires float")};v.floats=append(v.floats,n)};return nil}
func (v *Vector) get(idx any)(any,error){v.mu.Lock();defer v.mu.Unlock();i,ok:=idx.(int64);if !ok{return nil,fmt.Errorf("vector index must be int")};p,e:=normalizeIndex(i,v.size());if e!=nil{return nil,e};return v.at(p),nil}
func (v *Vector) set(idx,x any)error{v.mu.Lock();defer v.mu.Unlock();i,ok:=idx.(int64);if !ok{return fmt.Errorf("vector index must be int")};p,e:=normalizeIndex(i,v.size());if e!=nil{return e};if v.kind=="vector[int]" {n,ok:=x.(int64);if !ok{return fmt.Errorf("vector requires int")};v.ints[p]=n}else{n,ok:=x.(float64);if !ok{return fmt.Errorf("vector requires float")};v.floats[p]=n};return nil}
func (v *Vector) attr(name string)(any,error){if name=="dot" || name=="norm" {return &Builtin{Name:name,Fn:func(a []any)(any,error){return v.numeric(name,a)}},nil};if name=="push" {return &Builtin{Name:name,Fn:func(a []any)(any,error){if len(a)!=1{return nil,fmt.Errorf("push requires one argument")};return nil,v.push(a[0])}},nil};return nil,fmt.Errorf("vector has no attribute %s",name)}
func declaredValueType(x any)string{if v,ok:=x.(*Vector);ok{return v.kind};return typeName(x)}
func convertTyped(types map[int32]string,slot int32,typ string,x any)(any,error){if typ==""{typ=types[slot]};if typ!="vector[int]"&&typ!="vector[float]"{return x,nil};if l,ok:=x.(*List);ok{v:=&Vector{kind:typ};for _,e:=range l.Snapshot(){if err:=v.push(e);err!=nil{return nil,err}};return v,nil};return x,nil}

func (v *Vector) numeric(name string,args []any)(any,error){
 a:=v.Snapshot()
 if name=="norm" {
  if len(args)!=0{return nil,fmt.Errorf("norm requires no arguments")}
  n:=0.0
  for _,x:=range a {switch z:=x.(type){case int64:n=math.Hypot(n,float64(z));case float64:n=math.Hypot(n,z)}}
  return n,nil
 }
 if len(args)!=1{return nil,fmt.Errorf("dot requires one vector")}
 other,ok:=args[0].(*Vector);if !ok||other.kind!=v.kind{return nil,fmt.Errorf("dot requires matching vector types")}
 b:=a;if other!=v {b=other.Snapshot()}
 if len(a)!=len(b){return nil,fmt.Errorf("dot requires equal lengths")}
 if v.kind=="vector[int]" {
  var total int64
  for i,x:=range a {p,e:=intArith(bytecode.OpMul,x.(int64),b[i].(int64));if e!=nil{return nil,e};s,e:=intArith(bytecode.OpAdd,total,p.(int64));if e!=nil{return nil,e};total=s.(int64)}
  return total,nil
 }
 total:=0.0;for i,x:=range a {total+=x.(float64)*b[i].(float64)};return total,nil
}
