#!/bin/bash

# 定义玩家ID到数量的关联数组
declare -A user_data=(
    # 格式：["玩家ID"]=数量
    ["01963279926d7d96a5ea457408bc4976"]=100
    ["019647d657647041b654fd91c2d51101"]=100
)

# 遍历所有玩家数据
for user_id in "${!user_data[@]}"; do
    amount=${user_data[$user_id]}

    # 加钱
    echo "正在为玩家 ${user_id} 发放 ${amount} CBT_Gold..."
    python3 ./gmcmd-sender.py --cluster local --cmd credit_wallet --body '{"user_id": "'"${user_id}"'", "currency_code": "CBT_Gold", "amount": '"${amount}"'}'
    # 扣钱
    # echo "正在为玩家 ${user_id} 重置 CBT_Gold 至 0..."
    # python3 ./gmcmd-sender.py --cluster local --cmd debit_wallet_tozero --body '{"user_id": "'"${user_id}"'", "currency_code": "CBT_Gold"}'
    sleep 0.1
done

for user_id in "${!user_data[@]}"; do
    # 查钱
    echo "正在查询玩家 ${user_id} 的 CBT_Gold ..."
    python3 ./gmcmd-sender.py --cluster local --cmd get_wallet_by_code --body '{"user_id": "'"${user_id}"'", "currency_code": "CBT_Gold"}'
done

echo "全部操作完成！"
