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
- **当前的 `dapp` keystore 也要保留。** 更换 keystore 之后、填写这组配置之前新建的子钱包是用它加密的，再次更换 `dapp` keystore 后这些子钱包会解不开。
- **启动 server 前先确认配置填对。** 值填错（如多了空格或换行）不会报错，而新子钱包会用错误的密钥加密，改正配置后就解不开了。用新配置导出一个旧子钱包来验证，不报错即正确。这条命令会输出私钥，务必像下面这样丢弃输出：

  ```sh
  <worker> -config <配置文件> export-wallet <旧子钱包的 user_id> >/dev/null
  ```
- **重启 worker 前，先处理已人工补付的转账。** 解不开期间卡住的转账仍是已分配状态（`transfers.status = 2`），worker 重启后会自动付出，已经人工补付的会重复付款。先停掉 worker，查出这些转账并逐笔核对：

  ```sql
  SELECT id, trace_id, user_id, asset_id, amount, opponents, memo, created_at FROM transfers WHERE status = 2;
  ```

  不要直接把已补付的转账改为已处理（`status = 3`）：分配给它的 outputs（含找零部分）不会再被后续转账选中，这部分余额会留在子钱包里无法使用。发现已补付的转账时先不要启动 worker，处理好这一笔和它占用的 outputs 再启动。同一笔付款换了 `trace_id` 重新提交过的，两笔都会付出，也要先处理。两种情况都没有的不用处理。
