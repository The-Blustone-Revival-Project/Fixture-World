# SPDX-License-Identifier: GPL-3.0-only
"""Infrastructure checks only; this does not claim tutorial/gameplay acceptance."""
import json
import urllib.error
import urllib.parse
import urllib.request

if not __debug__:
    raise SystemExit("Run smoke checks without Python optimization.")

for url in ['http://127.0.0.1:18180/readyz','http://127.0.0.1:18185/healthz']:
 with urllib.request.urlopen(url,timeout=10) as r:assert r.status==200

def discover(installed):
    form = urllib.parse.urlencode({'app_code': '_SR', 'res_ver': installed, 'lang': 'en'}).encode()
    with urllib.request.urlopen('http://127.0.0.1:18180/launcher/GetBaseInfo', data=form, timeout=10) as r:
        response = json.load(r)
    assert response['result_code'] == 1, response['result_code']
    echoed = response['ret_data']['res_ver']
    assert type(echoed) is int and echoed == installed, (installed, echoed)
    return response

# Check fresh, synchronized and unrelated installed revisions.
result = discover(0)
discover(28010)
discover(314159)
assert result['ret_data']['pv_url']=='http://10.0.2.2:18180'
assert any(x['srv_id']==4 for x in result['ret_data']['app_srv_list'])
with urllib.request.urlopen('http://127.0.0.1:18180/reslist_28010.list', timeout=10) as r:
    assert r.status == 200 and r.read() == b'28010\n0\n0\n'
with urllib.request.urlopen('http://127.0.0.1:18180/reslist_1634804.list', timeout=10) as r:
    assert r.status == 200 and r.read() == b'28010\n0\n0\n'
retired = ['reslist_2000001.list', 'UI_TUTO_28010.pkg']
retired.extend(name + '_1634804.pkg' for name in ('CUT_T1', 'CUT_T2', 'UI_TUTO', 'VOICE_TUTO'))
for name in retired:
    try:
        with urllib.request.urlopen('http://127.0.0.1:18180/' + name, timeout=10) as r:
            raise AssertionError(f'Unexpected download available at {name}')
    except urllib.error.HTTPError as e:
        with e:
            assert e.code == 404, (name, e.code)
with urllib.request.urlopen('http://127.0.0.1:18180/profiles/default-v1.png',timeout=10) as r:
 assert r.status==200 and r.read(8)==b'\x89PNG\r\n\x1a\n'
assert all(urllib.parse.urlsplit(x['address']).scheme == 'http' and
           urllib.parse.urlsplit(x['address']).netloc == '10.0.2.2:18180'
           for x in result['ret_data']['url_list'])
urls = {row['url_key']: row for row in result['ret_data']['url_list']}
for key, slug in {'notice':'news', 'community':'forums', 'tip':'tips', 'help_desk':'support', 'customer_service':'support',
                  'rules_service':'play', 'rules_privacy':'privacy'}.items():
    path = '/resources/village/' + slug
    assert urls[key]['address'] == 'http://10.0.2.2:18180' + path and urls[key]['param_format'] == ''
    with urllib.request.urlopen('http://127.0.0.1:18180' + path, timeout=10) as r:
        body = r.read().decode()
        assert r.status == 200 and r.headers.get_content_type() == 'text/html'
        assert '<article>' in body and '</html>' in body and '://' not in body
print('PASS: local readiness, PV discovery, HTTP origin and build 28010 with zero packages.')
