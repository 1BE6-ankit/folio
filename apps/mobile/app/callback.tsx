import { Redirect } from "expo-router";

/** OAuth redirect target (folio://callback); the auth session consumes the code. */
export default function Callback() {
  return <Redirect href="/" />;
}
