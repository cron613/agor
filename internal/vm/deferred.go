package vm
import("fmt";"sync";"math")
type Uncertain struct{center,radius int64}
func makeUncertain(a []any)(any,error){
 if len(a)!=2{return nil,fmt.Errorf("uncertain expects center and radius")}
 c,ok:=a[0].(int64);r,ok2:=a[1].(int64)
 if !ok||!ok2||r<0||c<math.MinInt64+r||c>math.MaxInt64-r{return nil,fmt.Errorf("invalid uncertainty interval")}
 return &Uncertain{c,r},nil
}
func(u *Uncertain)attr(name string)(any,error){
 switch name{case "minimum","maximum","center","radius","contains":default:return nil,fmt.Errorf("unknown uncertainty method")}
 return &Builtin{Name:name,Fn:func(a []any)(any,error){
 if name=="contains"{if len(a)!=1{return nil,fmt.Errorf("contains expects one integer")};n,ok:=a[0].(int64);if !ok{return nil,fmt.Errorf("integer required")};return n>=u.center-u.radius&&n<=u.center+u.radius,nil}
 if len(a)!=0{return nil,fmt.Errorf("method expects no arguments")}
 switch name{case "minimum":return u.center-u.radius,nil;case "maximum":return u.center+u.radius,nil;case "center":return u.center,nil;default:return u.radius,nil}
 }},nil
}
type Lazy struct{mu sync.Mutex;fn any;value any;ready,running bool}
func makeLazy(a []any)(any,error){if len(a)!=1||!callable(a[0]){return nil,fmt.Errorf("lazy expects a callable")};return &Lazy{fn:a[0]},nil}
func(l *Lazy)attr(name string)(any,error){
 if name!="get"&&name!="evaluated"{return nil,fmt.Errorf("unknown lazy method")}
 return &Builtin{Name:name,ContextFn:func(v *VM,a []any)(any,error){
 if len(a)!=0{return nil,fmt.Errorf("lazy method expects no arguments")}
 l.mu.Lock()
 if name=="evaluated"{r:=l.ready;l.mu.Unlock();return r,nil}
 if l.ready{r:=l.value;l.mu.Unlock();return r,nil}
 if l.running{l.mu.Unlock();return nil,fmt.Errorf("lazy evaluation already running")}
 l.running=true;fn:=l.fn;l.mu.Unlock()
 defer func(){l.mu.Lock();l.running=false;l.mu.Unlock()}()
 r,e:=invokeCallable(v,fn,nil);if e!=nil{return nil,e}
 l.mu.Lock();l.value=r;l.ready=true;l.fn=nil;l.mu.Unlock();return r,nil
 }},nil
}
