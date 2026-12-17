// Served at /t.js for a customer CNAME such as t.brand.com. Keep this under 3KB gzipped.
export const TAG_JS = `(function(){
var p=new URLSearchParams(location.search),o={},i,k,parts,u=["fbclid","gclid","gbraid","wbraid","ttclid"];
function c(n){parts=document.cookie.split("; ");for(i=0;i<parts.length;i++){if(parts[i].indexOf(n+"=")==0)return decodeURIComponent(parts[i].slice(n.length+1))}return ""}
o._fbp=c("_fbp");o._fbc=c("_fbc");
for(i=0;i<u.length;i++){k=u[i];if(p.has(k))o[k]=p.get(k)}
p.forEach(function(v,n){if(n.indexOf("utm_")==0)o[n]=v});
navigator.sendBeacon("/collect",JSON.stringify(o));
})();`
