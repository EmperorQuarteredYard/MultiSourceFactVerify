## Q1
你管他的这么做就得了
## Q2
我来跟你讲什么是用户看不到detail：
在判定证据链接的可用性时，用户无法点击"显示详情"按钮来查看argument，而是只能看到fact_point，link，raw_key_text；在点击提交后，最终拼接的查证说明是综合head,argument,tail的结果，证据链接是link去重后的结果；在进入人工编辑时，也获取查证说明、证据链接等最终提交的内容。但是查证说明的出口需要加上rewriteIllusion函数，当前为返回原始值，之后可以改为thinking = "none"的 API调用
## Q3
单元格内换行
## Q4
新增 `GET /tasks/{id}/stats?date=YYYY-MM-DD`
## Q5
给了你网页搜索的能力，自己查文档
## 次要
暂时不做这个渠道