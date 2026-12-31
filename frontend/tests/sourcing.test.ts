import {test} from 'node:test';import assert from 'node:assert/strict';
import {imageSearch1688,sourcingImage} from '../src/sourcing.ts';
test('1688 search preserves the complete image URL as one parameter',()=>{
 const image='https://cdn.example.com/商品.jpg?token=a+b&size=800#image';
 const url=new URL(imageSearch1688(image));
 assert.equal(url.origin,'https://s.1688.com');assert.equal(url.pathname,'/youyuan/index.htm');assert.equal(url.searchParams.get('tab'),'imageSearch');assert.equal(url.searchParams.get('imageAddress'),new URL(image).href);assert.equal([...url.searchParams.keys()].length,2);
});
test('unavailable or unsafe images do not produce sourcing links',()=>{
 for(const image of [undefined,null,'','javascript:alert(1)','data:image/png;base64,abc','/private/image','https://user:password@example.com/image.jpg']){assert.equal(sourcingImage(image),'');assert.equal(imageSearch1688(image),'');}
 assert.equal(sourcingImage(' https://cdn.example.com/p.jpg '),'https://cdn.example.com/p.jpg');
});
