# MCP Architecture

## Component Overview Diagram

```mermaid
graph TB
    subgraph "Client Layer"
        TB[McpToolBridge<br/>tool_bridge.go]
        bridge[McpBridge<br/>bridge.go<br/>State Registry]
        sm[ServerManager<br/>manager.go]
        proto[ClientProtocol<br/>client.go<br/>Protocol Wrapper]
        
        TB -->|bridges| bridge
        TB -->|bridges| sm
        bridge -->|"FindServerForTool"|" client"
        sm -->|"GetServer"| proto
        
    end
    
    subgraph "Transport Layer"
        stdio[StdioTransport<br/>stdio.go<br/>Local Subprocess]
        remote[RemoteTransport<br/>http_client.go<br/>HTTP/SSE]
        sse[SSETransport<br/>sse_transport.go<br/>SSE over HTTP]
        
        sm -->|"StartAll"| stdio
        sm -->|"StartAll"| remote
    end
    
    subgraph "Protocol Types"
        toolDef[ToolDefinition<br/>tools/list response]
        resDef[ResourceDefinition<br/>resources/list response]
        callResult[CallToolResult<br/>tools/call response]
        initState[McpInitializeResult<br/>initialize response]
        
        proto -->|"discoverTools"| toolDef
        proto -->|"discoverResources"| resDef
        proto -->|"CallTool"| callResult
        stdio -->|"handles initialize"| initState
    end
    
    subgraph "Lifecycle"
        lc[Lifecycle<br/>lifecycle.go<br/>State Machine]
        
        state[State New → Starting → Running → Degraded → Stopping → Stopped]
        phase[Phase ConfigLoad → ServerRegistration → SpawnConnect → InitializeHandshake → ToolDiscovery → ResourceDiscovery → Ready → Invocation → Shutdown → Cleanup]
        
        lc -->|"tracks"| state
        lc -->|"tracks"| phase
        proto -->|"manages"| lc
        
    end
    
    subgraph "Wire Protocol"
        jsonRpc[JSON-RPC 2.0<br/>server.go]
        reqId[JsonRpcId<br/>request ID]
        errObj[JsonRpcError<br/>error object]
        reqMsg[JsonRpcRequest<br/>incoming request]
        respMsg[JsonRpcResponse<br/>outgoing response]
        
        jsonRpc -->|"defines"| reqId
        jsonRpc -->|"defines"| errObj
        jsonRpc -->|"defines"| reqMsg
        jsonRpc -->|"defines"| respMsg
        
        stdio -->|"reads stdin/writes stdout"| jsonRpc
    end
    
    subgraph "Bootstrap"
        bootstrap[McpClientBootstrap<br/>client_bootstrap.go]
        
        bootstrap -->|"creates"| stdio
        bootstrap -->|"creates"| remote
    end

    classDef component fill:#e1f5fe,stroke:#01579b,color:#000;
    classDef transport fill:#fff3e0,stroke:#e65100,color:#000;
    classDef protocol fill:#e8f5e9,stroke:#2e7d32,color:#000;
    classDef lifecycle fill:#fce4ec,stroke:#c62828,color:#000;
    classDef wire fill:#f3e5f5,stroke:#6a1b9a,color:#000;
    classDef bootstrap fill:#fffde7,stroke:#f9a825,color:#000;

    class bridge,state phase component;
    class stdio,remote,sse transport;
    class toolDef,resDef,callResult initState protocol;
    class lc lifecycle;
    class jsonRpc,reqId,errObj reqMsg respMsg wire;
    class bootstrap bootstrap;
```

## Lifecycle State Machine (Detailed)

```mermaid
stateDiagram-v2
    [*] --> ConfigLoad
    
    ConfigLoad --> ServerRegistration: valid transition
    ServerRegistration --> SpawnConnect: valid transition
    SpawnConnect --> InitializeHandshake: valid transition
    InitializeHandshake --> ToolDiscovery: valid transition
    InitializeHandshake --> ErrorSurfacing: initialize error (recoverable)
    
    ToolDiscovery --> ResourceDiscovery: valid transition
    ToolDiscovery --> Ready: no resources to discover
    ResourceDiscovery --> Ready: valid transition
    
    Ready --> Invocation: tool/resource call
    Invocation --> Ready: return to ready
    
    ErrorSurfacing --> Ready: recoverable error (1 attempt)
    ErrorSurfacing --> Shutdown: non-recoverable error
    
    any_phase --> ErrorSurfacing: any error during phase
    any_phase --> Shutdown: direct shutdown request
    
    Shutdown --> Cleanup: valid transition
    
    note right of ConfigLoad: Load settings.json<br/>parse MCP configs
    note right of InitializeHandshake: Send initialize,<br/>wait for response<br/>(ProtocolVersion 2025-03-26)
    note right of Ready: Server is ready<br/>tools & resources discovered
    note right of ErrorSurfacing: Error surfaced to user<br/>1 recoverable attempt allowed
```

## Tool Invocation Flow (Sequence Diagram)

```mermaid
sequenceDiagram
    participant App as Application (tool_executor.go)
    participant Bridge as McpToolBridge
    participant Reg as McpBridge (registry)
    participant SM as ServerManager
    participant Proto as ClientProtocol
    participant Client as MCP Client<br/>(stdio/http)
    participant Server as MCP Server
    
    App->>Bridge: CallTool(server, toolName, args)
    Bridge->>Reg: GetServer(server) - validate status
    Reg-->>Bridge: McpServerState (connected)
    
    Bridge->>SM: GetServer(server) - get protocol client
    SM-->>Bridge: ClientProtocol
    
    Bridge->>Proto: CallTool(toolName, args)
    Proto->>Client: Call("tools/call", params)
    Client->>Server: JSON-RPC tools/call request<br/>(stdin/stdout or HTTP POST)
    
    Server->>Server: dispatch -> handleToolsCall()
    Server-->>Client: JSON-RPC response<br/>McpToolCallResult
    
    Client-->>Proto: JsonRpcResponse
    Proto-->>Bridge: CallToolResult
    
    Bridge-->>App: CallToolResult (content, isError)
```

## Server Config Bootstrap Flow

```mermaid
flowchart LR
    subgraph Settings [.tastecode/settings.json]
        cfg[McpServerConfig<br/>stdio/remote/sse/sdk/proxy]
    end
    
    bootstrap[McpClientBootstrap<br/>FromScopedConfig]
    
    transport[McpClientTransport<br/>determine Kind from config type]
    
    subgraph Transport Types
        stdio[StdioTransport<br/>command + args + env]
        remote[RemoteTransport<br/>URL + headers + auth]
        sse[SSETransport<br/>SSE over HTTP]
        ws[WebSocketTransport<br/>WS endpoint]
        sdk[SdkTransport<br/>SDK name]
        proxy[ManagedProxyTransport<br/>proxy URL + ID]
    end
    
    subgraph Auth
        none[NoAuth<br/>(oauth: null)]
        oauth[OAuthConfig<br/>client_id, token_url,<br/>scopes, etc.]
    end
    
    cfg --> bootstrap
    bootstrap --> transport
    transport --> stdio
    transport --> remote
    transport --> sse
    transport --> ws
    transport --> sdk
    transport --> proxy
    remote --> none
    remote --> oauth
```

## Data Flow Summary

```mermaid
graph LR
    subgraph "Tool Discovery"
        D1[ServerManager<br/>StartAll] -->|Start server| C1[ClientProtocol.Start]
        C1 -->|"POST initialize"| S1[MCP Server]
        S1 -- return | C1
        C1 -->|discoverTools| T1[/tools/list/]
        S1 -- return | T1
        C1 -->|discoverResources| R1[/resources/list/]
        S1 -- return | R1
    end
    
    subgraph "Tool Invocation"
        I1[Application] -->|CallTool| B1[McpToolBridge]
        B1 -->|Validate server| Br1[McpBridge registry]
        B1 -->|Get protocol| M1[ServerManager.GetServer]
        M1 -- return | B1
        B1 -->|Call tool| P1[ClientProtocol.CallTool]
        P1 -->|"POST tools/call"| S2[MCP Server]
        S2 -- return | P1
    end
    
    subgraph "Resource Read"
        R2[Application] -->|ReadResource| Br2[McpBridge.ReadResource]
        Br2 -->|List resources| Br3[McpBridge.ListResources]
        Br3 -->|"GET resource"| S3[MCP Server<br/>resources/read]
        S3 -- return | R2
    end
    
    subgraph "Lifecycle Tracking"
        LC1[McpLifecycle] -->|track phases| P2[Phase tracker]
        LC1 -->|record errors| E1[ErrorSurfacing]
        LC1 -->|validate transitions| V1[State Machine]
    end

    classDef app fill:#e3f2fd,stroke:#1565c0;
    classDef core fill:#fff3e0,stroke:#e65100;
    classDef server fill:#e8f5e9,stroke:#2e7d32;
    classDef track fill:#fce4ec,stroke:#ad1457;

    class I1,R2 app;
    class B1,B2,M1,P1 core;
    class S1,S2,S3 server;
    class LC1,E1,V1 track;
```
