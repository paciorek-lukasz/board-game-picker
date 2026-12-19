import { Route, Routes } from "react-router";
import { Layout } from "./Layout";
import { RequireSignIn } from "./RequireSignIn";
import { RequireAdmin } from "./RequireAdmin";
import { AdminAccountsPage } from "../pages/AdminAccountsPage";
import { ProfilePage } from "../pages/ProfilePage";
import { PublicProfilePage } from "../pages/PublicProfilePage";
import { CatalogPage } from "../pages/CatalogPage";
import { GamePage } from "../pages/GamePage";
import { RecommendationsPage } from "../pages/RecommendationsPage";
import { TonightPage } from "../pages/TonightPage";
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
        <Route element={<RequireSignIn />}>
          <Route path="shelf" element={<ShelfPage />} />
          <Route path="recommendations" element={<RecommendationsPage />} />
          <Route path="tonight" element={<TonightPage />} />
          <Route path="profile" element={<ProfilePage />} />
          <Route path="users/:username" element={<PublicProfilePage />} />
          <Route element={<RequireAdmin />}>
            <Route path="admin/users" element={<AdminAccountsPage />} />
          </Route>
        </Route>
        <Route path="*" element={<PageMessage title="Page not found" />} />
      </Route>
    </Routes>
  );
}
