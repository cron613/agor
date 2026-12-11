package vm
import ("fmt";"sync")
type Storage struct {
 mu sync.Mutex
 kind string
 value any
 policy map[int32]string
 log []any
 limit int
 lo,hi int64
}
func makeStorage(kind string) func([]any)(any,error){
 return func(a []any)(any,error){
 n:=1;if kind=="history"{n=2};if kind=="bounded_value"{n=3}
 if len(a)!=n{return nil,fmt.Errorf("%s expects %d arguments",kind,n)}
 s:=&Storage{kind:kind,value:a[0],policy:map[int32]string{}}
 if kind=="history"{k,ok:=a[1].(int64);if !ok||k<1||k>100000{return nil,fmt.Errorf("invalid history capacity")};s.limit=int(k);s.log=[]any{a[0]}}
 if kind=="bounded_value"{lo,ok:=a[1].(int64);hi,ok2:=a[2].(int64);v,ok3:=a[0].(int64);if !ok||!ok2||!ok3||lo>hi||v<lo||v>hi{return nil,fmt.Errorf("invalid integer bounds")};s.lo,s.hi=lo,hi}
 return s,nil
 }
}
func(s *Storage) attr(name string)(any,error){
 switch name{case "get","set","increment":case "static","dynamic":if s.kind!="adaptive"{return nil,fmt.Errorf("not adaptive")};case "log","undo","previous":if s.kind!="history"{return nil,fmt.Errorf("not history")};default:return nil,fmt.Errorf("unknown storage method %s",name)}
 return &Builtin{Name:name,Fn:func(a []any)(any,error){
 s.mu.Lock();defer s.mu.Unlock()
 n:=0;if name=="set"||name=="static"{n=1};if len(a)!=n{return nil,fmt.Errorf("%s expects %d arguments",name,n)}
 switch name{
 case "get":return s.value,nil
 case "dynamic":delete(s.policy,0);return nil,nil
 case "static":t,ok:=a[0].(string);if !ok||t==""{return nil,fmt.Errorf("expected type name")};return nil,storeTyped(s.policy,0,t,s.value)
 case "log":return &List{Items:append([]any(nil),s.log...)},nil
 case "previous":if len(s.log)<2{return nil,fmt.Errorf("no previous value")};return s.log[len(s.log)-2],nil
 case "undo":if len(s.log)<2{return nil,fmt.Errorf("no previous value")};s.log[len(s.log)-1]=nil;s.log=s.log[:len(s.log)-1];s.value=s.log[len(s.log)-1];return s.value,nil
 }
 var v any
 if name=="increment"{i,ok:=s.value.(int64);if !ok||i==1<<63-1{return nil,fmt.Errorf("cannot increment")};v=i+1}else{v=a[0]}
 if s.kind=="bounded_value"{i,ok:=v.(int64);if !ok||i<s.lo||i>s.hi{return nil,fmt.Errorf("value outside bounds")}}
 if err:=storeTyped(s.policy,0,"",v);err!=nil{return nil,err}
 s.value=v
 if s.kind=="history"{if len(s.log)==s.limit{copy(s.log,s.log[1:]);s.log[len(s.log)-1]=v}else{s.log=append(s.log,v)}}
 return v,nil
 }},nil
}
