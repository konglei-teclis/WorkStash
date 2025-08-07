#!/bin/bash

# 我的本地服账号示例 019817a6a5737870b6eb98c5f0dc56ad
user_id="019817a6a5737870b6eb98c5f0dc56ad"

echo "封禁账号"
python3 ./gmcmd-sender.py --cluster local --cmd ban_player --body '{"user_id": "'"${user_id}"'","type": "login","duration":2000000,"message":"GM封禁","comment":"GM"}'

# echo "解封账号"
# python3 ./gmcmd-sender.py --cluster local --cmd unban_player --body '{"user_id": "'"${user_id}"'","type": "login"}'