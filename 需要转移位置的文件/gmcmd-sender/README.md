# gmcmd-sender

GM指令发送工具

## Usage

```bash
lh10tools$ python3 gmcmd-sender/gmcmd-sender.py -h
usage: gmcmd-sender.py [-h] [--cluster CLUSTER] [--cmd CMD] [--body BODY]

LH10 Gm Command Sender

options:
  -h, --help         show this help message and exit
  --cluster CLUSTER  cluster name, default "jx-integration"
  --cmd CMD          gm command
  --body BODY        request body
```

## Example

```bash
lh10tools$ python3 gmcmd-sender/gmcmd-sender.py
Enter the gm command to execute: get_wallet
Enter the body of the request: {"user_id":"019523538c48707ea09f41ebab4227dd"}
200
{"Balances":{"VP":{"Balance":9670,"SubWallets":{"Other":{"Balance":9670,"Origin":"Other"}}},"TP":{"Balance":14100,"SubWallets":{"Other":{"Balance":14100,"Origin":"Other"}}},"HERO":{"Balance":0,"SubWallets":{"Other":{"Balance":0,"Origin":"Other"}}}}}
```

```bash
/lh10tools$ python3 gmcmd-sender/gmcmd-sender.py --cmd credit_wallet --body '{"user_id":"019523538c48707ea09f41ebab4227dd","currency_code":"VP","amount":20}'
200

```

```bash
lh10tools$ python3 gmcmd-sender/gmcmd-sender.py --cluster local
Enter the gm command to execute: get_wallet
Enter the body of the request: {"user_id":"019512f354557ce08958afe08ce5179b"}
200
{"Balances":{"VP":{"Balance":421,"SubWallets":{"Other":{"Balance":421,"Origin":"Other"},"Minus":{"Balance":0,"Origin":"Minus"}}},"TP":{"Balance":14340,"SubWallets":{"Other":{"Balance":14340,"Origin":"Other"}}},"HERO":{"Balance":0,"SubWallets":{"Other":{"Balance":0,"Origin":"Other"}}}}}
```

## Port-Forward

因为目前阿里云集群上 gms 服务已经开启了白名单，所以访问阿里云集群的 gms 服务需要通过端口转发的方式实现。端口转发命令：（podname 可以输入 `netease-gms` 后通过 Tab 键进行补全）

```bash
kubectl --kubeconfig <your-kubeconfig> port-forward -n jx-integration netease-gms-netease-gms-dcc867769-l6drx 12345:8080
```

开启转发后，使用 sender 工具时指定 `cluster` 参数为 `port-forward` 即可。
