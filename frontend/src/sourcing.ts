export function sourcingImage(value:unknown):string {
 if(typeof value!=='string'||!value.trim())return '';
 try{const url=new URL(value.trim());if(!['https:','http:'].includes(url.protocol)||url.username||url.password)return '';return url.href;}catch{return '';}
}
export function imageSearch1688(value:unknown):string {
 const image=sourcingImage(value);if(!image)return '';
 const url=new URL('https://s.1688.com/youyuan/index.htm');url.searchParams.set('tab','imageSearch');url.searchParams.set('imageAddress',image);return url.href;
}
