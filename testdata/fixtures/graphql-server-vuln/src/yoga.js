const { createYoga } = require("graphql-yoga");

module.exports = createYoga({ schema, graphiql: true, maskedErrors: false });
