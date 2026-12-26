# safe-wallet

## 更换 dapp keystore 后继续使用旧子钱包

子钱包的 PIN 和 spend key 加密后存在数据库里，默认用 `dapp` keystore 推导的密钥加解密。换过 `dapp` keystore 后，旧子钱包会解不开、无法付款。这时在 server 和 worker 的配置里都加上旧 app 的 keystore，两边填一样的值：

```yaml
encryption:
  client_id: "旧 app 的 client_id"
  session_id: "旧 app 的 session_id"
  private_key: "旧 app 的 private_key"
```

- 三项都填：新子钱包用旧 keystore 推导的密钥加密；读取时先用它解密，解不开再用 `dapp` 推导的密钥。
- 都不填：只用 `dapp` 推导的密钥。
- 只填一部分：启动失败，日志会指出缺哪一项。

注意事项：

- `private_key` 按原样参与推导，必须与当时 `dapp` 配置里的写法完全一致，不要转换格式。当时只填了 `session_private_key` 的，把那个值填到这里的 `private_key`。
- 旧 keystore 只用来推导密钥，不会登录 Mixin。
- **旧 keystore 要长期保留。** 配置后新建的子钱包也用它加密，删掉或改动这组配置，这些子钱包和旧子钱包都会解不开。
- **重启 worker 前，先处理已人工补付的转账。** 解不开期间卡住的转账仍是已分配状态（`transfers.status = 2`），worker 重启后会自动付出，已经人工补付的会重复付款。先停掉 worker，查出这些转账：

  ```sql
  SELECT id, trace_id, user_id, asset_id, amount, created_at FROM transfers WHERE status = 2;
  ```

  逐笔核对，只把确认已人工补付的改为已处理（`status = 3`），再启动 worker：

  ```sql
  UPDATE transfers SET status = 3 WHERE trace_id = '已人工补付的 trace_id' AND status = 2;
  ```
