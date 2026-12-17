export const TAG_JS = `(function(){
var names=["fbclid","gclid","gbraid","wbraid","ttclid"];
function cookie(name){
  var parts=document.cookie.split("; "),i,row;
  for(i=0;i<parts.length;i++){
    row=parts[i].replace(/^ /,"");
    if(row.indexOf(name+"=")==0)return decodeURIComponent(row.slice(name.length+1));
  }
  return "";
}
function payload(){
  var params=new URLSearchParams(location.search);
  var out={_fbp:cookie("_fbp"),_fbc:cookie("_fbc")};
  var i,name;
  for(i=0;i<names.length;i++){name=names[i];if(params.has(name))out[name]=params.get(name);}
  params.forEach(function(value,name){if(name.indexOf("utm_")==0)out[name]=value;});
  return out;
}
function deliver(body){
  var raw=JSON.stringify(body);
  if(navigator.sendBeacon&&navigator.sendBeacon("/collect",raw))return;
  fetch("/collect",{method:"POST",body:raw,keepalive:true,credentials:"include",headers:{"content-type":"text/plain"}});
}
function stamp(anchor){
  var token=cookie("cv_ref");
  if(!token||!anchor||!anchor.href)return;
  var url;
  try{url=new URL(anchor.href,location.href);}catch(e){return;}
  if(url.hostname!="wa.me"&&url.hostname!="ig.me")return;
  var mark="[Ref: #"+token+"]";
  var text=url.searchParams.get("text")||"";
  if(text.indexOf(mark)<0)url.searchParams.set("text",text?text+" "+mark:mark);
  anchor.href=url.toString();
}
document.addEventListener("click",function(event){
  var node=event.target&&event.target.closest?event.target.closest("a"):null;
  if(!node)return;
  var host="";
  try{host=new URL(node.href,location.href).hostname;}catch(e){return;}
  if(host!="wa.me"&&host!="ig.me")return;
  stamp(node);
  deliver(payload());
},true);
deliver(payload());
})();
`
