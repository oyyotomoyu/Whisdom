import type { AuthUser, Permission } from "../../store/types";
import type { LoginPayload, LoginResponse } from "./index";

interface DevAccount {
  accessToken: string;
  email: string;
  password: string;
  user: AuthUser;
}

const devAccounts: DevAccount[] = [
  {
    accessToken: "dev-access-token-admin",
    email: "admin@whisdom.local",
    password: "1234",
    user: {
      id: "dev-admin",
      name: "Development Admin",
      email: "admin@whisdom.local",
      role: "administrator",
      permissions: [
        "chat.use",
        "materials.read",
        "materials.upload",
        "materials.delete",
        "corrections.create",
        "corrections.read",
        "corrections.delete",
        "users.read",
        "users.manage",
        "models.read",
        "models.manage",
        "system.manage",
      ] satisfies Permission[],
    },
  },
  {
    accessToken: "dev-access-token-user",
    email: "user@whisdom.local",
    password: "1234",
    user: {
      id: "dev-user",
      name: "Development User",
      email: "user@whisdom.local",
      role: "user",
      permissions: ["chat.use"] satisfies Permission[],
    },
  },
];

// Mock authentication must be explicitly enabled. The Vite development
// server normally talks to the real backend through its /api proxy, so
// enabling fake tokens merely because NODE_ENV is development makes every
// protected backend request fail with 401.
const mockAuthEnabled = import.meta.env.VITE_ENABLE_MOCK_AUTH === "true";

export function isDevMode() {
	return mockAuthEnabled;
}

export function getDevCredentials() {
  const [admin] = devAccounts;
  return {
    username: admin.email,
    password: admin.password,
  };
}

export function getDevLoginResponse(payload: LoginPayload): LoginResponse | null {
	if (mockAuthEnabled) {
    const account = devAccounts.find(
      (candidate) => candidate.email === payload.username && candidate.password === payload.password
    );

    if (account) {
      return {
        access_token: account.accessToken,
        user: account.user,
      };
    }
  }

  return null;
}

export function getDevCurrentUser(): AuthUser | null {
	if (mockAuthEnabled) {
    const stored = localStorage.getItem("whisdom_auth");
    const account = stored ? devAccounts.find((candidate) => stored.includes(candidate.accessToken)) : undefined;

    if (account) {
      return account.user;
    }
  }

  return null;
}

export function isDevSession() {
  return getDevCurrentUser() != null;
}
