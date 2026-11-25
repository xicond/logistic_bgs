-- check_auth.lua: HAProxy Lua subrequest authentication via FastHTTP microservice
local function get_header_value(tbl)
    if not tbl then return nil end
    if type(tbl) == "table" then
        return tbl[0] or tbl[1]
    end
    return tostring(tbl)
end

core.register_action("check_auth", { "http-req" }, function(txn)
    -- 1. Bypass CORS preflight OPTIONS requests
    local method = txn.sf:method()
    if method == "OPTIONS" then
        return
    end

    -- 2. Bypass public, ping, probe, healthcheck, login, and refresh routes
    local path = txn.sf:path()
    if path == "/api/ping" or path == "/ping" or path == "/api/probe" or path == "/probe" or path == "/healthz" or path == "/gateway-healthz" or path == "/api/v1/auth/login" or path == "/api/v1/auth/refresh" then
        txn:set_var("txn.auth_ok", true)
        return
    end

    -- 3. Extract Authorization header, with query parameter ?token= fallback
    local auth = txn.sf:req_hdr("Authorization")
    if not auth or auth == "" then
        local token = txn.sf:url_param("token")
        if token and token ~= "" then
            auth = "Bearer " .. token
        end
    end

    if not auth or auth == "" then
        txn:set_var("txn.auth_ok", false)
        return
    end

    -- 4. Target pool resolution for blue/green routing (defaults to dev auth-fasthttp:8082)
    local pool = txn:get_var("txn.pool")
    local auth_host = "auth-fasthttp:8082"
    if pool == "blue" then
        auth_host = "bgs_auth_fast_blue:8082"
    elseif pool == "green" then
        auth_host = "bgs_auth_fast_green:8082"
    end

    local env_host = os.getenv("AUTH_FAST_HOST")
    if env_host and env_host ~= "" then
        auth_host = env_host
    end

    -- 5. Non-blocking subrequest to FastHTTP microservice
    local query = txn.sf:query()
    local full_uri = path
    if query and query ~= "" then
        full_uri = path .. "?" .. query
    end

    local client_ip = txn.sf:req_hdr("x-forwarded-for")
    if not client_ip or client_ip == "" then
        client_ip = tostring(txn.sf:src())
    end
    local referer = txn.sf:req_hdr("referer") or ""

    local hc = core.httpclient()
    local ok, res = pcall(function()
        return hc:get{
            url = "http://" .. auth_host .. "/_check_auth",
            headers = {
                ["authorization"] = { auth },
                ["x-original-method"] = { method },
                ["x-original-uri"] = { full_uri },
                ["x-forwarded-for"] = { client_ip },
                ["referer"] = { referer }
            }
        }
    end)

    if ok and res and res.status == 200 then
        txn:set_var("txn.auth_ok", true)
        if res.headers then
            local uid = get_header_value(res.headers["x-user-id"])
            local role = get_header_value(res.headers["x-user-role"])
            local name = get_header_value(res.headers["x-user-name"])
            if uid then txn:set_var("txn.user_id", uid) end
            if role then txn:set_var("txn.user_role", role) end
            if name then txn:set_var("txn.user_name", name) end
        end
    else
        txn:set_var("txn.auth_ok", false)
    end
end)
