import DataLoader from "dataloader";

export interface Order {
  id: string;
  status: "OPEN" | "CANCELLED";
  total: string;
}

const orders = new Map<string, Order>([["1", { id: "1", status: "OPEN", total: "10.00" }]]);

export const orderLoader = () => new DataLoader<string, Order | undefined>(async (ids) => ids.map((id) => orders.get(id)));

export const resolvers = {
  Query: {
    order: (_: unknown, args: { id: string }) => orders.get(args.id) ?? null,
  },
  Mutation: {
    cancelOrder: (_: unknown, args: { input: { orderId: string } }) => {
      const order = orders.get(args.input.orderId);
      if (!order) {
        return { order: null, errors: [{ message: "Order not found.", code: "NOT_FOUND" }] };
      }
      order.status = "CANCELLED";
      return { order, errors: [] };
    },
  },
};
