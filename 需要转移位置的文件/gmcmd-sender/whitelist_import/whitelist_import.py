import requests


SERVICE_ADMIN_URL = 'http://service-admin-jx-integration.localtest.me:16100'
SERVICE_ADMIN_COOKIE = '''
Paste Your Cookie Here
'''


def add_whitelist(urs, employee_id, employee_name, corp_mail):
    resp = requests.post(f'{SERVICE_ADMIN_URL}/api/thunderbyte/whitelist/{urs}', json={
        "urs": urs,
        "employee_id": employee_id,
        "employee_name": employee_name,
        "corp_mail": corp_mail,
    }, headers={'Cookie': SERVICE_ADMIN_COOKIE.strip()})
    print(resp.status_code, resp.text)


if __name__ == '__main__':
    with open('lh10_whitelist.txt', 'r', encoding='utf8') as f:
        whitelist = f.read().splitlines()
    for line in whitelist:
        _, _, name, email, urs = line.split()
        id = email.split('@')[0] if email.split('@')[1] == 'corp.netease.com' else email
        print(f"name: {name}, email: {email}, urs: {urs}, id: {id}")
        add_whitelist(urs, id, name, email)
        print()
