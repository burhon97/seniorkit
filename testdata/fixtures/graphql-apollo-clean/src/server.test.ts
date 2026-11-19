import { describe, expect, it } from "vitest";
import { server } from "./server.js";

describe("cancelOrder", () => {
  it("returns a user error for an unknown order", async () => {
    const res = await server.executeOperation({
      query: "mutation Cancel($id: ID!) { cancelOrder(input: { orderId: $id }) { errors { code } } }",
      variables: { id: "missing" },
    });
    expect(res.body.kind === "single" && res.body.singleResult.data).toEqual({ cancelOrder: { errors: [{ code: "NOT_FOUND" }] } });
  });
});
