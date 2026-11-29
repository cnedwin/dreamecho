import type { SessionManager, NetworkPort, SessionBinding } from '../../dreamecho-client-core/src/index.ts';

export class SessionExpiredError extends Error {
  constructor(){super('The session has expired. Reconnect through the development host.');this.name='SessionExpiredError';}
}

/** All owner transports share this boundary, including queue writes and SSE admission. */
export function sessionNetwork(session:SessionManager,network:NetworkPort,onExpired?:(binding:SessionBinding)=>void):NetworkPort{
  return {...network,fetch:async(input,options)=>{
    const binding=session.capture();
    const response=await network.fetch(input,options);
    try{session.assertCurrent(binding);}catch(error){void response.body?.cancel().catch(()=>{});throw error;}
    if(response.status===401){
      void response.body?.cancel().catch(()=>{});
      try{onExpired?.(binding);}catch{/* Credential disposal below must still run. */}
      // A callback may already have cleared or replaced the owner. Never clear its successor.
      try{session.assertCurrent(binding);session.switchSession(null);}catch{/* Original binding is gone. */}
      throw new SessionExpiredError();
    }
    return response;
  }};
}
