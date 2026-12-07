import json, os, gzip, hashlib
def rec(n):
    ms=[{"name":f"family{i%20}/model-{i}:7b-q4_K_M","digests":[hashlib.sha256(os.urandom(8)).hexdigest()],"nodes":{"private":1,"trusted":2,"public":3}} for i in range(n)]
    return json.dumps({"version":1,"models":ms,"free_slots":2,"max_concurrent":2,"min_node_trust":"public"},separators=(',',':')).encode()
print("models full_raw full_gzip  bucket_table_hex(256x32B) bucket_gzip  bucket+1entry")
for n in (10,50,100,256):
    r=rec(n); tbl=json.dumps([hashlib.sha256(os.urandom(4)).hexdigest() for _ in range(256)]).encode()
    one=len(rec(1))
    print(n,len(r),len(gzip.compress(r)),len(tbl),len(gzip.compress(tbl)),len(tbl)+one)
