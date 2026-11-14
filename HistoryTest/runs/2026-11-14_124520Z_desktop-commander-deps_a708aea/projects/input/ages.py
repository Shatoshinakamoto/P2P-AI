import json,sys,subprocess,concurrent.futures as cf
d=json.load(open(sys.argv[1]))
pk={}
for k,v in d['packages'].items():
    if not k or 'version' not in v or v.get('inBundle'): continue
    name=k.split('node_modules/')[-1]; pk[(name,v['version'])]=1
def age(nv):
    n,ver=nv
    r=subprocess.run(['npm','view',f'{n}@{ver}','time','--json'],capture_output=True,text=True,timeout=60)
    try: return n,ver,json.loads(r.stdout).get(ver,'?')
    except Exception: return n,ver,'?'
with cf.ThreadPoolExecutor(24) as ex: res=list(ex.map(age,pk))
new=[r for r in res if r[2]=='?' or r[2]>=sys.argv[2]]
print(len(res),'packages;',len(new),'published on or after',sys.argv[2]); 
for r in sorted(new,key=lambda x:x[2]): print(*r)
