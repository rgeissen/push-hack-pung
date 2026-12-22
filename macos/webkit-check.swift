// webkit-check <url> <width> <height> <script.js> <folder> <dark|light>: a page in this Mac's WebKit; the script is the body of an
// async function that says "ok" or what is wrong (macos/webkit-check.sh). "log ..." to its handler is printed, a name is a picture.
import WebKit
import AppKit
let A=CommandLine.arguments, a=NSApplication.shared; a.setActivationPolicy(.accessory)
let W=Double(A[2])!,H=Double(A[3])!
class D:NSObject,WKNavigationDelegate,WKScriptMessageHandlerWithReply{
 func userContentController(_ c:WKUserContentController,didReceive m:WKScriptMessage,replyHandler r:@escaping(Any?,String?)->Void){
  let b=m.body as? String ?? ""
  if b.hasPrefix("log "){print(b.dropFirst(4));fflush(stdout);r(1,nil);return}
  let c=WKSnapshotConfiguration();c.snapshotWidth=NSNumber(value:W)
  w.takeSnapshot(with:c){i,_ in if let i,let t=i.tiffRepresentation,let p=NSBitmapImageRep(data:t)?.representation(using:.png,properties:[:]){try? p.write(to:URL(fileURLWithPath:A[5]+"/"+b+".png"))};r(1,nil)}}
 func webView(_ v:WKWebView,didFinish n:WKNavigation!){let s=try! String(contentsOfFile:A[4],encoding:.utf8)
  v.callAsyncJavaScript(s,arguments:[:],in:nil,in:.page){r in switch r{case .success(let x):let s=x as? String ?? "";print("  "+s);exit(s=="ok" ? 0 : 1);case .failure(let e):print("ERR",e,(e as NSError).userInfo);exit(1)}}}}
let d=D();let cfg=WKWebViewConfiguration();cfg.userContentController.addScriptMessageHandler(d,contentWorld:.page,name:"h")
cfg.preferences.inactiveSchedulingPolicy = .none
let w=WKWebView(frame:NSRect(x:0,y:0,width:W,height:H),configuration:cfg);w.navigationDelegate=d
w.appearance=NSAppearance(named:A.count > 6 && A[6]=="light" ? .aqua : .darkAqua)
let n=NSWindow(contentRect:NSRect(x:40,y:40,width:W,height:H),styleMask:[.borderless],backing:.buffered,defer:false);n.contentView=w;n.orderFrontRegardless()
w.load(URLRequest(url:URL(string:A[1])!));DispatchQueue.main.asyncAfter(deadline:.now()+300){print("late");exit(2)}
a.run()
