// The demo accounts are shared by everybody who visits a demo deployment. Their password is
// public on such a deployment and is put into the build (VITE_DEMO_PASSWORD); without it there are
// no buttons. The admin account is never here.
const demoPassword: string = import.meta.env.VITE_DEMO_PASSWORD ?? "";
const demoUsernames = ["demo.collector", "demo.casual", "demo.newbie"];

export const demoAccounts = demoPassword
  ? demoUsernames.map((username) => ({ username, password: demoPassword }))
  : [];
