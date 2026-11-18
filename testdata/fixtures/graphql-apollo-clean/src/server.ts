import { readFileSync } from "node:fs";
import { ApolloServer } from "@apollo/server";
import { startStandaloneServer } from "@apollo/server/standalone";
import { ApolloArmor } from "@escape.tech/graphql-armor";
import { resolvers } from "./resolvers.js";

const typeDefs = readFileSync(new URL("./schema.graphql", import.meta.url), "utf8");
const armor = new ApolloArmor({ maxDepth: { n: 8 }, costLimit: { maxCost: 5000 }, maxAliases: { n: 15 } });
const production = process.env.NODE_ENV === "production";

export const server = new ApolloServer({
  typeDefs,
  resolvers,
  ...armor.protect(),
  introspection: !production,
  includeStacktraceInErrorResponses: !production,
});

if (process.env.NODE_ENV !== "test") {
  const { url } = await startStandaloneServer(server, { listen: { port: Number(process.env.PORT ?? 4000) } });
  console.log(`GraphQL API at ${url}`);
}
