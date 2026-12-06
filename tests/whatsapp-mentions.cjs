const assert=require('node:assert/strict');
require('reflect-metadata');
const {ChattingController}=require('./dist/api/chatting.controller');
const {WhatsappSession}=require('./dist/core/abc/session.abc');
const {WhatsappSessionGoWSCore}=require('./dist/core/engines/gows/session.gows.core');
const {messages}=require('./dist/core/engines/gows/grpc/gows');
const session={
 engine:'GOWS',
 session:new messages.Session({name:'fixture'}),
 getGroupParticipants:async()=>[{id:'111@lid'},{id:'222@lid'},{id:'333@lid'}],
 getSessionMeInfo:()=>({id:'555@c.us',lid:'333@lid'}),
 resolveMentionsAll:WhatsappSession.prototype.resolveMentionsAll,
 hooks:{activity:{promise:async()=>{}},wid:{chat:{promise:async x=>x},mention:{promise:async x=>x}}},
 messageResponse:(_,x)=>x,
 sendText:WhatsappSessionGoWSCore.prototype.sendText,
 client:{SendMessage:(req,fn)=>{sent.push(req.toObject());fn(null,{toObject:()=>({})})}}
};
const sent=[];
const c=new ChattingController({getWorkingSession:async()=>session});
(async()=>{
 const t={session:'fixture',chatId:'12345@g.us',text:'Thanks @111!',mentions:['111@lid']};
 await c.sendText(t);
 await c.sendText({...t,text:'Team update @all',mentions:['all']});
 assert.deepEqual(sent[0].mentions,['111@lid']);assert.deepEqual(sent[1].mentions,['all']);assert.equal(sent[1].text,'Team update @all');
 await c.sendText({...t,text:'literal @all',mentions:[]});assert.deepEqual(sent[2].mentions,[]);
 await assert.rejects(c.sendText({...t,mentions:['all','111@lid']}));
 await assert.rejects(c.sendText({...t,chatId:'111@c.us',mentions:['all']}));
 console.log('Installed WAHA controller and GOWS adapter: individual tag retained; explicit all preserved and plain text does not trigger it; direct-chat all rejected. No WhatsApp transport connected.');
})().catch(e=>{console.error(e);process.exit(1)});
