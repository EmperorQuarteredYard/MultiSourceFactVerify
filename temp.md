因为项目之前的后端架构存在较大的职责不明确的隐患，打算完全重做该项目，目前的设计已经写到docs\design\new，另有补充：
  1. 整体架构分为客户层、服务层、基础层，其中用户层主要包括拓展端、用户端、管理端，不使用容器；服务层(MSFV-server)采用
  gin框架，向客户层提供标注批次、任务入库，标注任务处理，数据驾驶舱等，不再关心是xlsx导入、page导入，key的设计也使得其
  能较好地作为一个MCP服务器，提供事实核验的接口；基础层包括调用的外部设备如大模型提供商、搜索服务提供商，知识库(MSFV-k
  nowledge)也视作基础层的一部分
  2. 技术栈：客户端采用react框架，构建为网站和拓展；服务端采用gin框架+JWT(向用户端、管理端提供)+apikey(向拓展端提供)+r
  edis包(不再使用单独容器)。容器包括pgvector,MSFV-server,MSFV-knowledge,redis。原有的api/worker分离废除，redis...其实
  不要也不是不可以
  3. 部署形态：2核50GB+2GB 4M腾讯云服务器，docker
  4. 强调server分层：reposity/LLM/agentTool-service-controller。service鉴权、开启事务，controller解析请求、处理下游错
误、给出响应
  1. 流式输出，追踪TTFT、TTAFT、token/s，并能对应到提示词版本、模型提供商、task_id
  2. 不得引用旧版本的内容，直接表示"做错过哪里"，而是自然地融入设计文档，指出何处该怎么设计