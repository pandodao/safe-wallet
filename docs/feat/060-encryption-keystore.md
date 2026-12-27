# safe-wallet 用单独配置的旧 app keystore 加解密子钱包

## 理解与目标

主钱包换过 keystore 后，旧子钱包的 PIN 和 spend key 解不开，无法付款。新增一组配置，填旧 app 的 client_id、session_id 和 private_key，专门用来加解密它们。

## 范围

- 做：server 和 worker 支持新配置 `encryption`，加测试和 README 说明。
- 不做：迁移命令；改数据库；改密钥推导方式；改生产配置。
- 依赖：无

## 用户可见行为

```yaml
encryption:
  client_id: "旧 app 的 client_id"
  session_id: "旧 app 的 session_id"
  private_key: "旧 app 的 private_key"
```

- 填了：用这三项推导的密钥加解密。读取时解不开，再用 `dapp` 推导的密钥试一次，让换 keystore 之后新建的子钱包也能用。
- 不填：和现在一样。
- 只填一部分：启动失败，说明缺哪一项。

## 验收条件

1. 填旧 keystore 后，旧子钱包能读出，新子钱包用旧 keystore 的密钥加密；用 `dapp` 密钥加密的子钱包也能读出。
   验证：go test。
2. 不填时，推导出的密钥与改动前相同。
   验证：go test。
3. 都解不开时，以及配置缺项时报错，错误里不含密钥、私钥、PIN 或 spend key。
   验证：go test。
4. README 写明配置方法、旧 keystore 要长期保留、重启前先处理已人工补付的转账。
   验证：读 README。

## 决定与假设

- owner 在 #6643 决定直接填旧 app 的三项。旧 keystore 只用来推导密钥，不登录 Mixin。
- private_key 按原样参与推导，写法要与当时一致。
- 威胁模型：防止配错后用错密钥、密钥出现在日志和错误里；不防能读到配置和数据库的人。
