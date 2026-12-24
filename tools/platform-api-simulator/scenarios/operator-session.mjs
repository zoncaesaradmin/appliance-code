const credentials = {
  "sim-operator": {
    operatorUserId: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
    username: "sim-operator", displayName: "Simulator Operator", domain: "local", authMethod: "password",
    permissions: ["providers.manage", "geo.read", "geo.write"],
  },
  "sim-geo-reader": {
    operatorUserId: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
    username: "sim-geo-reader", displayName: "Simulator Geo Reader", domain: "local", authMethod: "password",
    permissions: ["geo.read"],
  },
};

const accessDuration = 15 * 60 * 1000;
const refreshDuration = 8 * 60 * 60 * 1000;

export function operatorSessions(issueToken, lookup) {
  const access = new Map();
  const refresh = new Map();
  function actor(headers) {
    const token = /^Bearer ([a-f0-9]{32})$/.exec(headers.authorization ?? "")?.[1];
    return lookup(access, token)?.session;
  }
  function tokens(session) {
    const pair = { session };
    pair.accessToken = issueToken(access, pair, accessDuration);
    pair.refreshToken = issueToken(refresh, pair, refreshDuration);
    return { accessToken: pair.accessToken, refreshToken: pair.refreshToken, accessExpiresAt: new Date(Date.now() + accessDuration).toISOString() };
  }
  function revoke(pair) {
    access.delete(pair.accessToken);
    refresh.delete(pair.refreshToken);
  }
  const login = ({ input, reply, problem }) => {
    const { username, password, domain = "" } = input;
    if (typeof username !== "string" || typeof password !== "string" || typeof domain !== "string" ||
        !["", "local"].includes(domain.trim().toLowerCase())) return problem(400, "Invalid operator credentials.");
    const session = Object.hasOwn(credentials, username) && credentials[username];
    if (!session || password !== "zon-simulator-only") return problem(401, "Invalid operator credentials.");
    return reply(200, tokens(session));
  };
  return { actor, routes: [
    ["POST", "/api/v1/operator/auth/login", "public", login],
    ["POST", "/api/v1/auth/login", "public", login],
    ["GET", "/api/v1/auth/session", "operator", ({ operator, reply }) => reply(200, operator)],
    ["POST", "/api/v1/auth/refresh", "public", ({ input, reply, problem }) => {
      const pair = lookup(refresh, input.refreshToken);
      if (!pair) return problem(401, "Sign in again to continue.");
      revoke(pair);
      return reply(200, tokens(pair.session));
    }],
    ["POST", "/api/v1/auth/logout", "operator", ({ headers, reply }) => {
      const pair = lookup(access, headers.authorization.slice("Bearer ".length));
      if (pair) revoke(pair);
      return reply(204);
    }],
  ] };
}
