#!/usr/bin/env python3
# CI'in otomatik imzalamada actigi "Created via API" gelistirme sertifikalarini izler.
#   asc_sertifika.py once <dosya>   : mevcut kimlikleri dosyaya yazar
#   asc_sertifika.py temizle <dosya>: dosyada olmayan (bu calismada acilan) sertifikalari iptal eder
import json, os, sys, time, urllib.request
import jwt
kid, iss, yol = os.environ['ASC_KEY_ID'], os.environ['ASC_ISSUER_ID'], os.environ['ASC_KEY_PATH']
tok = jwt.encode({'iss': iss, 'iat': int(time.time()), 'exp': int(time.time()) + 900, 'aud': 'appstoreconnect-v1'},
                 open(yol).read(), algorithm='ES256', headers={'kid': kid})
def istek(m, p):
    r = urllib.request.Request('https://api.appstoreconnect.apple.com' + p, method=m, headers={'Authorization': 'Bearer ' + tok})
    b = urllib.request.urlopen(r, timeout=60).read()
    return json.loads(b) if b else {}
def api_sertifikalari():
    d = istek('GET', '/v1/certificates?limit=200&fields[certificates]=certificateType,displayName')['data']
    return {c['id'] for c in d if c['attributes']['certificateType'] in ('DEVELOPMENT', 'IOS_DEVELOPMENT')
            and c['attributes'].get('displayName') == 'Created via API'}
kip, dosya = sys.argv[1], sys.argv[2]
if kip == 'once':
    json.dump(sorted(api_sertifikalari()), open(dosya, 'w'))
else:
    once = set(json.load(open(dosya))) if os.path.exists(dosya) else None
    if once is None:
        print('onceki liste yok, temizlik atlandi'); sys.exit(0)
    for i in sorted(api_sertifikalari() - once):
        istek('DELETE', '/v1/certificates/' + i); print('iptal:', i)
