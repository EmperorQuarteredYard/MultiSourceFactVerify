扁平结构，不区分 sub-fact 层级。**不输出 `raw_key_text` 与 `illusion` 包装**。

只输出一个 JSON 对象，不要有多余文字、不要代码块围栏。字段如下：

- `adoption_status`：五值之一。
- `rewritten_claim`：仅「改写」时填写，其余为空字符串。
- `head`：字符串，总述整体判断。
- `content`：数组，长度不得超过 4，每个元素为一条证据：
  - `link`：证据链接，如有则必须真实且相关，禁止编造。
  - `argument`：以「根据 xx 指出／提到／显示……」的形式说明该证据如何支撑判断。
  - `authority`：布尔，只能是 `true` 或 `false`。
- `tail`：字符串，整体结论。

无需生成 `fact_point`。

## 输出结构模板

```json
{
  "adoption_status": "采纳|改写|无法确定|无需查证|语义不明",
  "rewritten_claim": "",
  "head": "",
  "content": [
    {
      "link": "",
      "argument": "",
      "authority": false
    }
  ],
  "tail": ""
}
```

## 示例

### 输入

陆光祖是明朝万历朝名臣。

### 输出

```json
{
  "adoption_status": "采纳",
  "rewritten_claim": "",
  "head": "该事实点正确。",
  "content": [
    {
      "link": "https://example.com/h",
      "argument": "根据上述档案数据库条目，陆光祖为平湖人，嘉靖二十六年进士，万历年间累迁工部右侍郎，后复起官至吏部尚书。",
      "authority": false
    }
  ],
  "tail": "上述资料表明，陆光祖确为万历朝重臣，该事实点成立。"
}
```
