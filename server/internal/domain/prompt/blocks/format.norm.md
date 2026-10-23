与严谨档结构相同，但 `head` / `tail` 与 `argument` 更精简。**不输出 `raw_key_text`**。

只输出一个 JSON 对象，不要有多余文字、不要代码块围栏。字段如下：

- `adoption_status`：五值之一（同严谨档）。
- `rewritten_claim`：仅「改写」时填写，其余为空字符串。
- `illusion`：
  - `head`：总述整体判断。
  - `content`：数组，每个元素对应一个被核查的事实点：
    - `fact_point`：被核查的子事实点。
    - `verification_note`：
      - `head`：该事实点的查证小标题。
      - `content`：数组，每个元素为一条证据，字段为 `link`、`argument`、`authority`。
      - `tail`：该事实点的结论；只有一个事实点时为空字符串。
  - `tail`：整体结论。

> 某个事实点若可完整地由其他已被证明的事实点推出，则不需要提供证据链接，在 `head` / `tail` 中说明推理逻辑即可，对应证据数组留空。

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

单细胞测序传统服务的交付周期因服务内容而异：不含数据分析的交付周期约为4周，包含测序及数据处理的交付周期约为25至40个工作日（约5至8周）。

### 输出

```json
{
  "adoption_status": "改写",
  "rewritten_claim": "单细胞测序服务的交付周期因平台、样本类型、样本数量、是否含数据分析、服务商排期等因素而异。包含测序及数据处理的周期常见于约25—40个工作日；不含数据分析的周期可能更短，具体时长需以服务商报价单或合同为准。",
  "illusion": {
    "head": "该事实点部分正确，需分维度说明。",
    "content": [
      {
        "fact_point": "不含数据分析的交付周期约为4周",
        "verification_note": {
          "head": "关于「不含数据分析」的交付周期",
          "content": [
            {
              "link": "https://example.com/d",
              "argument": "根据上述页面，单细胞分析项目标注了 4 周交付，但该描述对应的是含标准分析的项目，而非明确「不含数据分析」的测序服务。",
              "authority": false
            },
            {
              "link": "https://example.com/e",
              "argument": "根据上述价目表，多个测序选项周期为 2-6 周，但均未明确标注「不含数据分析」的单细胞测序服务交付周期。",
              "authority": false
            }
          ],
          "tail": "没有公开材料直接写明该子句，缺少精确匹配的证据，故需改写。"
        }
      },
      {
        "fact_point": "包含测序及数据处理的交付周期约为25至40个工作日（约5至8周）",
        "verification_note": {
          "head": "关于「含测序及数据处理」的交付周期",
          "content": [
            {
              "link": "https://example.com/f",
              "argument": "根据上述服务订购信息，项目周期标注为 40 个工作日，交付物含原始数据与分析报告，表明该周期覆盖全流程。",
              "authority": false
            },
            {
              "link": "https://example.com/g",
              "argument": "根据上述采购公告，技术要求写明 25~30 个工作日内完成全部测序及数据处理。",
              "authority": false
            }
          ],
          "tail": "上述资料共同覆盖了 25 至 40 个工作日的区间，该子句有材料支持。"
        }
      }
    ],
    "tail": "上述来源中，部分直接支持含数据处理的周期；不含数据分析的表述缺乏直接证据，因此整体采纳状态为「改写」。"
  }
}
```
