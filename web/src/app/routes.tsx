import { Route, Routes } from "react-router";
import { Layout } from "./Layout";
import { RequireSignIn } from "./RequireSignIn";
import { ComingSoonPage } from "../pages/ComingSoonPage";
import { CatalogPage } from "../pages/CatalogPage";
import { GamePage } from "../pages/GamePage";
import { ShelfPage } from "../pages/ShelfPage";
import { LoginPage } from "../pages/LoginPage";
import { RegisterPage } from "../pages/RegisterPage";
import { PageMessage } from "../components/PageMessage";

export function AppRoutes() {
  return (
    <Routes>
      <Route element={<Layout />}>
        <Route index element={<CatalogPage />} />
        <Route path="games/:gameId" element={<GamePage />} />
        <Route path="login" element={<LoginPage />} />
        <Route path="register" element={<RegisterPage />} />
        <Route path="users/:username" element={<ComingSoonPage title="Profile" />} />
        <Route element={<RequireSignIn />}>
          <Route path="shelf" element={<ShelfPage />} />
          <Route path="recommendations" element={<ComingSoonPage title="For you" />} />
          <Route path="tonight" element={<ComingSoonPage title="Tonight" />} />
          <Route path="profile" element={<ComingSoonPage title="Your profile" />} />
          <Route path="admin/users" element={<ComingSoonPage title="Accounts" />} />
        </Route>
        <Route path="*" element={<PageMessage title="Page not found" />} />
      </Route>
    </Routes>
  );
}
