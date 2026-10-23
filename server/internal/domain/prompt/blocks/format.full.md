只输出一个 JSON 对象，不要有多余文字、不要代码块围栏。字段如下：

- `adoption_status`：字符串，取值必须是 `["采纳","改写","无法确定","无需查证","语义不明"]` 之一。
- `rewritten_claim`：字符串。改写后的事实点；若 `adoption_status` 为「改写」必须填写；若为「采纳」「无法确定」「无需查证」「语义不明」，必须为空字符串（字段仍需保留）。
- `illusion`：对象，查证说明与证据结构。必须包含：
  - `head`：字符串，总述整体判断。
  - `content`：数组，每个元素对应一个被核查的事实点：
    - `fact_point`：字符串，被核查的子事实点。
    - `verification_note`：对象：
      - `head`：字符串，该事实点的查证小标题。
      - `content`：数组，每个元素为一条证据：
        - `link`：字符串，证据链接，如有则必须真实且相关，禁止编造；无法确定、无需查证、语义不明可为空字符串。
        - `argument`：字符串，以「根据 xx 指出／提到／显示……」或相似格式说明该证据如何支撑判断；`xx` 表示网页来源，引用的原文不得编造。
        - `raw_key_text`：字符串数组，网页原文摘录，用于支撑 `argument`。
        - `authority`：布尔，该链接是否为权威来源。只能是 `true` 或 `false`。
      - `tail`：字符串，该事实点的结论。当只有一个事实点时，该部分为空字符串。
  - `tail`：字符串，整体结论。

## 输出结构模板

```json
{
  "adoption_status": "采纳|改写|无法确定|无需查证|语义不明",
  "rewritten_claim": "",
  "illusion": {
    "head": "",
    "content": [
      {
        "fact_point": "",
        "verification_note": {
          "head": "",
          "content": [
            {
              "link": "",
              "argument": "",
              "raw_key_text": [],
              "authority": false
            }
          ],
          "tail": ""
        }
      }
    ],
    "tail": ""
  }
}
```

## 完整示例

### 输入

2026年半固态（混合固液）电池量产电芯的能量密度普遍达到350-420Wh/kg；2026年披露装车的半固态电池产品能量密度多集中在350-400Wh/kg。

### 输出

```json
{
  "adoption_status": "采纳",
  "rewritten_claim": "",
  "illusion": {
    "head": "该事实点正确。",
    "content": [
      {
        "fact_point": "2026年半固态（混合固液）电池量产电芯的能量密度普遍达到350-420Wh/kg",
        "verification_note": {
          "head": "关于能量密度普遍值",
          "content": [
            {
              "link": "https://example.com/a",
              "argument": "根据上述百科条目指出：量产电芯能量密度普遍达350-420Wh/kg，实验室或特定产品已超过500Wh/kg。",
              "raw_key_text": ["量产电芯能量密度普遍达350-420Wh/kg"],
              "authority": false
            },
            {
              "link": "https://example.com/b",
              "argument": "根据上述资讯报道指出：传统液态电池能量密度已接近上限，而2026年量产的半固态电池能量密度普遍达到350-420Wh/kg。",
              "raw_key_text": ["2026年量产的半固态电池，能量密度普遍达到350-420Wh/kg"],
              "authority": false
            }
          ],
          "tail": "故该事实点准确。"
        }
      },
      {
        "fact_point": "2026年披露装车的半固态电池产品能量密度多集中在350-400Wh/kg",
        "verification_note": {
          "head": "关于装车产品能量密度区间",
          "content": [
            {
              "link": "https://example.com/c",
              "argument": "根据上述报道指出：多款车型搭载的固态电池均为混合固液路线，能量密度集中在350-400Wh/kg。",
              "raw_key_text": ["能量密度集中在350-400Wh/kg"],
              "authority": false
            }
          ],
          "tail": "故该事实点准确。"
        }
      }
    ],
    "tail": "上述资料从量产电芯普遍水平与装车产品实际数据两个维度交叉论证，该事实点正确。"
  }
}
```
