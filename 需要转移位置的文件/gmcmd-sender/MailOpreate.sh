#!/bin/bash

# 定义玩家数据
declare -A player_mails=(
    # 第一条记录
    ["player1_user_id"]="019817a6a5737870b6eb98c5f0dc56ad"
    ["player1_mail_id"]="ce526a37-3a93-4b43-a409-ec29dac71995"
    ["player1_reason"]="GM"
    ["player1_source"]="GMCMD"

    # 第二条记录
    ["player2_user_id"]="01985418f2cd7a11a26db0971c353595"
    ["player2_mail_id"]=""
    ["player2_reason"]="GM"
    ["player2_source"]="GMCMD"
)

#遍历读取玩家数据
for player_num in {1..2}; do
    echo -e "\n正在删除玩家${player_num}的邮件："
    user_id="${player_mails[player${player_num}_user_id]}"
    mail_id="${player_mails[player${player_num}_mail_id]}"
    reason="${player_mails[player${player_num}_reason]}"
    source="${player_mails[player${player_num}_source]}"

    echo "用户ID: $user_id"
    echo "邮件ID: $mail_id"
    echo "原因: $reason"
    echo "来源: $source"

    echo "新增definition邮件/ 自定义邮件"
    python3 ./gmcmd-sender.py --cluster local --cmd send_player_mail --body '{"definition_id": "df385bff-8a68-418f-96cf-70edf226f816","player_ids": ["'"${user_id}"'"],"reason": "GMOP"}'

    echo "删除邮件"
    python3 ./gmcmd-sender.py --cluster local --cmd delete_player_mail --body '{"user_id": "'"${user_id}"'","mail_id": "'"${mail_id}"'","reason": "'"${reason}"'","source": "'"${source}"'"}'

    echo "删完再查一次 不带mailid默认查全部邮件"
    result=$(python3 ./gmcmd-sender.py --cluster local --cmd get_player_mail --body '{"user_id": "'"${user_id}"'"}')
    echo "$result"

    echo "删完再查一次 带mailid"
    result=$(python3 ./gmcmd-sender.py --cluster local --cmd get_player_mail --body '{"user_id": "'"${user_id}"'","mail_id": "'"${mail_id}"'"}')
    echo "$result"
done

echo "操作完成！"
