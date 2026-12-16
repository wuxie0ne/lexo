# 可选离线服务（实验）

使用 Python 3.11 创建独立虚拟环境并激活，在本目录运行以下命令。首次安装需要网络、模型存储空间及 Hugging Face 访问能力。请仅从可信来源取得模型。语音需要系统安装 espeak-ng 及英语语言资源。

```sh
python -m pip install -r requirements.txt
python lexo.py install zh-en en-zh voice
python -m spacy download en_core_web_sm
python lexo.py serve
```

保持服务运行，在 Lexo 设置把模型地址设为 `http://127.0.0.1:18463/v1`、模型名填 `opus`，清空翻译密钥，朗读选 Kokoro。仅支持中英短句互译，输入纯英文按 Enter 原样展示，Ctrl/Cmd+Enter 英译中。深入解析和英文润色需改用通用模型。首次调用需加载模型。服务仅监听本机，无身份验证，适合个人设备。

模型目录为用户主目录下的 `.lexo-models`，可从其他设备复制同名子目录。用 `python lexo.py list` 查看，安装命令可单独指定包并更新。关闭服务后运行 `python lexo.py remove voice` 可删除语音包，翻译包同理。内置词典、历史联想、系统朗读均不依赖此服务。
