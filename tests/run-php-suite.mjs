import { spawn, execFileSync } from 'node:child_process';
import { mkdirSync, createWriteStream } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';
import net from 'node:net';
import { randomUUID } from 'node:crypto';
const root=path.resolve(path.dirname(fileURLToPath(import.meta.url)),'..');
const suite=process.argv[2] || 'guests';
const prefix=({guests:'guests','closed-payments':'payments',search:'search','collector-orders':'collector'})[suite];
if (!prefix) throw Error('Suite desconocida');
const dir=path.join(root,'build',prefix+'-'+randomUUID().slice(0,8)); mkdirSync(dir,{recursive:true});
const socket=net.createServer(); await new Promise(r=>socket.listen(0,'127.0.0.1',r)); const port=socket.address().port; await new Promise(r=>socket.close(r));
const php=path.join(root,'build/php/php.exe'), args=['-n','-d','extension_dir='+path.join(root,'build/php/ext'),'-d','extension=pdo_sqlite'];
const server=spawn(php,[...args,'-S','127.0.0.1:'+port,'-t',root,path.join(root,'router.php')],{env:{...process.env,MERIENDAX_DATA_DIR:dir},windowsHide:true,stdio:['ignore','pipe','pipe']});
const log=createWriteStream(path.join(dir,'server.log')); server.stdout.pipe(log); server.stderr.pipe(log);
try {
  for (let n=0;n<100;n++) { try { const r=await fetch('http://127.0.0.1:'+port); if(r.ok)break; } catch {} await new Promise(r=>setTimeout(r,50)); }
  console.log(execFileSync(php,[...args,path.join(root,'tests',suite+'.php'),'http://127.0.0.1:'+port,dir],{encoding:'utf8',windowsHide:true,timeout:120000}));
} finally { server.kill();log.end(); console.log('Datos aislados: '+dir); }
