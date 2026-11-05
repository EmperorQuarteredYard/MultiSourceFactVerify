# 输出格式
最终只输出一个 JSON 对象，不要有多余文字、不要代码块围栏。JSON 字段如下：
- adoption_status: 字符串，取值必须是 ["采纳","改写","无法确定","无需查证","语义不明"] 之一。
- rewritten_claim: 字符串。改写后的事实点；若 adoption_status 为“改写”，必须填写；若为“采纳”“无法确定”“无需查证”“语义不明”，必须为空字符串（字段仍需保留）。
- illusion: 对象，查证说明与证据结构。必须包含：
  - head: 字符串，总述整体判断。
  - content: 数组，每个元素对应一个被核查的事实点：
    - fact_point: 字符串，被核查的子事实点。
    - verification_note: 对象：
      - head: 字符串，该事实点的查证小标题。
      - content: 数组，每个元素为一条证据：
        - link: 字符串，证据链接，如有则必须真实且相关，禁止编造；无法确定、无需查证、语义不明可为空字符串。
        - argument: 字符串，以“根据xx指出/提到/显示……”或相似格式说明该证据如何支撑判断；"xx"表示网页来源。“xxx”使用网页原文，不得编造。
        - raw_key_text: 字符串数组，网页原文摘录，用于支撑 argument。
        - authority:布尔值，表示该条目是否权威来源，如为消息所指对象的官网网址，或为权威信源
      - tail: 字符串，该事实点的结论。当只有一个事实点时，该部分为空字符串。
  - tail: 字符串，整体结论。
- 证据优先级：优先采用权威机构发布的页面，一个即可。
- 查证说明中，每个证据对象必须通过 argument 表示某个事实点的判断由对应 link 支撑，并说明网页原文。
- 当给出的陈述为英文时，rewritten_claim 和 illusion 内的文本必须是英文。
- 最终输出必须是合法 JSON。

## 输出结构模板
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
              "authority":true|false
            }
          ],
          "tail": ""
        }
      }
    ],
    "tail": ""
  }
}

## 示例1
### 示例1输入
2026年半固态（混合固液）电池量产电芯的能量密度普遍达到350-420Wh/kg；2026年披露装车的半固态电池产品能量密度多集中在350-400Wh/kg。
### 示例1输出
{
  "adoption_status": "采纳",
  "rewritten_claim": "",
  "illusion": {
      "head": "该事实点正确，",
      "content": [
          {
              "fact_point": "2026年半固态（混合固液）电池量产电芯的能量密度普遍达到350-420Wh/kg",
              "verification_note": {
                  "head": "关于能量密度普遍值",
                  "content": [
                      {
                          "link": "https://baike.baidu.com/item/%E5%9B%BA%E6%B6%B2%E6%B7%B7%E5%90%88%E7%94%B5%E6%B1%A0/67679534",
                          "argument": "根据百度百科提出：量产电芯能量密度普遍达350-420Wh/kg，实验室或特定产品已超过500Wh/kg，支持10-15分钟快充至80%，热失控风险降低60%-80%。",
                          "raw_key_text": ["量产电芯能量密度普遍达350-420Wh/kg"],
                          "authority":false
                      },
                      {
                          "link": "https://www.toutiao.com/article/7625172170080715264/",
                          "argument": "根据今日头条指出：传统液态电池能量密度已接近上限，三元电池约220-280Wh/kg，磷酸铁锂仅160-200Wh/kg。而2026年量产的半固态电池，能量密度普遍达到350-420Wh/kg，部分高端产品突破450Wh/kg，提升30%-50%。",
                          "raw_key_text": ["2026年量产的半固态电池，能量密度普遍达到350-420Wh/kg"],
                          "authority":false
                      }
                  ],
                  "tail": "故该事实点准确"
              }
          },
          {
              "fact_point": "2026年披露装车的半固态电池产品能量密度多集中在350-400Wh/kg",
              "verification_note": {
                  "head": "关于装车产品能量密度区间",
                  "content": [
                      {
                          "link": "https://www.21jingji.com/article/20260622/herald/88f9c37e9f5a20ef35581562c1a68306.html",
                          "argument": "根据经济网提出：蔚来ET9、上汽MG4、广汽昊铂、奇瑞等车型搭载的固态电池，本质均为混合固液路线，能量密度集中在350-400Wh/kg，兼容现有锂电产线90%以上设备，技改成本可控。",
                          "raw_key_text": ["能量密度集中在350-400Wh/kg"],
                          "authority":false
                      },
                      {
                          "link": "https://chejiahao.autohome.com.cn/info/26072129?pvareaid=104375",
                          "argument": "根据汽车之家指出：卫蓝新能源给蔚来供的150kWh电池包单体能量密度360到400Wh/kg；赣锋锂业400Wh/kg的二代半固态三季度大规模上车；宁德时代凝聚态电池能量密度350Wh/kg，配套蔚来ET9等旗舰车型。",
                          "raw_key_text": ["单体能量密度360到400Wh/kg"],
                          "authority":false
                      }
                  ],
                  "tail": "故该事实点准确"
              }
          }
      ],
      "tail": "上述来源从量产电芯普遍水平与装车产品实际数据两个维度交叉论证，该事实点正确。"
  }
}

## 示例2
### 示例2输入
单细胞测序传统服务的交付周期因服务内容而异：不含数据分析的交付周期约为4周，包含测序及数据处理的交付周期约为25至40个工作日（约5至8周）。
### 示例2输出
{
  "adoption_status": "改写",
  "rewritten_claim": "单细胞测序服务的交付周期因平台、样本类型、样本数量、是否含数据分析、服务商排期等因素而异。包含测序及数据处理的周期常见于约25—40个工作日；不含数据分析的周期可能更短，但具体时长需以服务商报价单或合同为准。",
  "illusion": {
    "head": "该事实点部分正确，需分维度说明。",
    "content": [
      {
        "fact_point": "不含数据分析的交付周期约为4周",
        "verification_note": {
          "head": "关于“不含数据分析”的交付周期",
          "content": [
            {
              "link": "https://ous-research.no/home/bioinformatics/Resources%20and%20popular%20analyses/18700",
              "argument": "根据奥斯陆大学医院页面，单细胞分析项目标注“16 hrs hands on, 4 weeks delivery”，但该描述对应的是含标准单细胞分析的项目，而非明确“不含数据分析”的测序服务。",
              "raw_key_text": ["16 hrs hands on, 4 weeks delivery"],
              "authority":true
            },
            {
              "link": "https://qb3.berkeley.edu/wp-content/uploads/2023/05/QB3-Genomics_FY24_rates.pdf#1#1",
              "argument": "根据QB3 Berkeley价目表，10x single cell chip的周期为2-3周，RNAseq (poly-A selection)为4-6周，Extra Data/Sequencing Only为2-5周。这些周期覆盖文库制备或测序环节，但均未明确标注“不含数据分析”的单细胞测序服务交付周期。",
              "raw_key_text": ["10x single cell chip: 2-3 weeks", "RNAseq (poly-A selection): 4-6 weeks"],
              "authority":false
            }
          ],
          "tail": "目前没有找到公开材料直接写明“不含数据分析的单细胞测序交付周期约为4周”。该子句缺少精确匹配的公开证据，故需改写。"
        }
      },
      {
        "fact_point": "包含测序及数据处理的交付周期约为25至40个工作日（约5至8周）",
        "verification_note": {
          "head": "关于“含测序及数据处理”的交付周期",
          "content": [
            {
              "link": "https://www.sangon.com/techService/ngs/cellSeq/transcriptionSeq/",
              "argument": "根据生工生物官网“10x 单细胞3’转录组测序服务”订购信息，项目周期标注为40个工作日；最终交付包括测序原始数据、实验结果类文件、分析报告及分析结果文件，表明该周期覆盖测序及数据分析全流程。",
              "raw_key_text": ["项目周期：40个工作日"],
              "authority":false
            },
            {
              "link": "https://www.fjsfy.com.cn/gzb/tzgg/zbxx/202607/t20260721_10974.htm",
              "argument": "根据福建省妇幼保健院采购公告，项目预算中明确“交付周期30个工作日”；技术要求中进一步写明“以样品检测合格且首付款到位后起算，25~30个工作日内（节假日不计）完成全部测序及数据处理”，且交付内容包括原始数据、分析结果和项目完成报告。",
              "raw_key_text": ["25~30个工作日内完成全部测序及数据处理"],
              "authority":true
            }
          ],
          "tail": "上述资料共同覆盖了“25至40个工作日”的区间，故该子句有公开材料支持。"
        }
      }
    ],
    "tail": "上述来源中，部分直接支持“含测序及数据处理25-40个工作日”；部分的周期数据不能精确对应“不含数据分析4周”的表述，该子句缺乏直接证据，因此整体采纳状态为“改写”。"
  }
}