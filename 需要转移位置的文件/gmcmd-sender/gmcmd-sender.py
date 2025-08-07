import requests
import time
import hmac
import hashlib
import base64
import argparse
import os
import json


def send_gmcmd(host: str, client_id: str, client_secret: str, cmd: str, body: str):
    method = "POST"
    path = f"/gmcmd/{cmd}"
    url = host + path
    timestamp = str(int(time.time()))

    message = f"{method}\n{path}\n{timestamp}\n{body}"
    sig = hmac.new(client_secret.encode('ascii'), message.encode(), hashlib.sha256).digest()
    sig = base64.b64encode(sig).decode()

    headers = {
        "Content-Type": "application/json",
        "Client-Id": client_id,
        "Timestamp": timestamp,
        "Signature": sig,
    }
    response = requests.post(url, headers=headers, data=body.encode())
    print(response.status_code)
    print(response.text)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description='LH10 Gm Command Sender')
    parser.add_argument('--cluster', type=str, default='jx-integration', help='cluster name, default "jx-integration"')
    parser.add_argument('--cmd', type=str, default='', help='gm command')
    parser.add_argument('--body', type=str, default='', help='request body')
    args = parser.parse_args()

    current_dir = os.path.dirname(os.path.abspath(__file__))
    with open(os.path.join(current_dir, 'configs.json'), 'r') as f:
        configs = json.load(f)
    config = configs[args.cluster]

    cmd = args.cmd or input("Enter the gm command to execute: ")
    body = args.body or input("Enter the body of the request: ")
    send_gmcmd(config['host'], config['client_id'], config['client_secret'], cmd, body)
