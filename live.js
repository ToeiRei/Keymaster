// reloads the page when its file changes
{let seen;setInterval(async()=>{try{const r=await Promise.all([location.pathname,'km.css','setup.css','app.css'].map(f=>fetch(f,{method:'HEAD',cache:'no-store'})));const now=r.map(x=>x.headers.get('last-modified')).join();if(seen&&now!==seen)location.reload();seen=now}catch{}},2000)}
