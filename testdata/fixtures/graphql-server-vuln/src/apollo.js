const { ApolloServer } = require("@apollo/server");

const server = new ApolloServer({
  typeDefs,
  resolvers,
  introspection: true,
  csrfPrevention: false,
  includeStacktraceInErrorResponses: true,
  allowBatchedHttpRequests: true,
});
module.exports = server;
