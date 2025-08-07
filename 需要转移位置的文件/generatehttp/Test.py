import requests
import json
url = "http://qa.leihuo.netease.com:8420"
f = open('api.json', 'rb')
interface = json.loads(f.read().decode("utf8"))
ret = requests.post(url + "/api/protocol_repository/protocol_upload", json=interface)
print(ret.text)